package main

import (
	"context"
	"errors"
	"fmt"
	"os/user"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/Tensai75/fslock"
	"github.com/Tensai75/nntpFastDirectSearch"
	"github.com/Tensai75/nzbparser"
	progressbar "github.com/schollz/progressbar/v3"
)

var directSearch *nntpFastDirectSearch.DirectSearch
var startDate time.Time
var forwardHours time.Duration
var backwardHours time.Duration

var FormatNumberWithApostrophe = func(n uint) string {
	return nntpFastDirectSearch.FormatNumberWithApostrophe(n)
}

func nzbdirectsearch(engine SearchEngine, name string) error {

	if len(results) > 0 && conf.Directsearch.Skip {
		Log.Info("Results already available. Skipping search based on config settings.")
		return nil
	}

	// validate config and arguments
	if conf.Directsearch.Username == "" || conf.Directsearch.Password == "" {
		return errors.New("no or incomplete credentials for usenet server")
	}
	if conf.Directsearch.Host == "" {
		return errors.New("no usenet server host provided")
	}
	if conf.Directsearch.Port <= 0 || conf.Directsearch.Port > 65535 {
		return errors.New("invalid usenet server port")
	}
	// validate arguments - without both parameters the post can never be
	// located, so make it explicit rather than a generic engine failure
	if len(args.Groups) == 0 {
		return errors.New("no group provided - the direct search needs the 'g' parameter(s) of the NZBLNK to locate the post")
	}
	if args.Time.IsZero() {
		return errors.New("no date provided - the direct search needs the 'd' parameter of the NZBLNK to locate the post")
	}
	if conf.Directsearch.Connections <= 0 {
		conf.Directsearch.Connections = 20
	}
	if conf.Directsearch.Hours <= 0 {
		conf.Directsearch.Hours = 12
	}
	if conf.Directsearch.ForwardHours <= 0 {
		conf.Directsearch.ForwardHours = 12
	}
	if conf.Directsearch.Step <= 0 {
		conf.Directsearch.Step = 20000
	}
	if conf.Directsearch.OverviewTimeout <= 0 {
		conf.Directsearch.OverviewTimeout = 5
	}
	if conf.Directsearch.OverviewRetries <= 0 {
		conf.Directsearch.OverviewRetries = 3
	}
	if conf.Directsearch.StartMessageScannerStep <= 0 {
		conf.Directsearch.StartMessageScannerStep = 500
	}
	if conf.Directsearch.StartMessageScannerTolerance <= 0 {
		conf.Directsearch.StartMessageScannerTolerance = 30
	}
	if conf.Directsearch.SpeedMeasurementLines <= 0 {
		// set SpeedMeasurementLines based on Step, but limit it to a minimum of 1000 and a maximum of 5000
		conf.Directsearch.SpeedMeasurementLines = min(1000, max(5000, conf.Directsearch.Step/5))
		// if SpeedMeasurementLines exceeds half of Step, disable slow scan restart
		if conf.Directsearch.SpeedMeasurementLines > conf.Directsearch.Step/2 {
			conf.Directsearch.DisableSlowScanRestart = true
		}
	}
	if conf.Directsearch.SlowConnectionThreshold <= 0 {
		conf.Directsearch.SlowConnectionThreshold = 0.5
	}
	if conf.Directsearch.NzbCompletionCheckInterval <= 0 {
		conf.Directsearch.NzbCompletionCheckInterval = 1000
	}
	if conf.Directsearch.LinesChannelSize <= 0 {
		conf.Directsearch.LinesChannelSize = 100 // default value for LinesChannelSize
	}

	// set start date and calculate forward and backward scan durations
	startDate = args.Time
	forwardHours = time.Duration(conf.Directsearch.ForwardHours) * time.Hour
	backwardHours = time.Duration(conf.Directsearch.Hours) * time.Hour
	if !args.IsTimestamp {
		forwardHours += 24 * time.Hour
	}

	// acquire lock if configured to allow only one instance of the direct search
	if conf.Directsearch.OneInstanceOnly {
		lock, err := acquireLock()
		if err != nil {
			return fmt.Errorf("failed to acquire lock: %v", err)
		}
		defer lock.Unlock()
	}

	// initialize nntp pool
	if err := initNntpPool(); err != nil {
		return err
	} else {
		defer pool.Close()
	}

	// initialize direct search
	directSearchCtx, directSearchCtxCancel := context.WithCancel(context.Background())
	defer directSearchCtxCancel()
	var err error
	directSearch, err = nntpFastDirectSearch.New(pool, directSearchCtx)
	if err != nil {
		return err
	}
	directSearchConfig := nntpFastDirectSearch.DirectSearchConfig{
		Connections:                uint(conf.Directsearch.Connections),
		MessageScannerStep:         uint(conf.Directsearch.Step),
		OverviewRetries:            uint(conf.Directsearch.OverviewRetries),
		OverviewTimeout:            uint(conf.Directsearch.OverviewTimeout),
		StartMessageScannerStep:    uint(conf.Directsearch.StartMessageScannerStep),
		StartMessageDateTolerance:  time.Duration(conf.Directsearch.StartMessageScannerTolerance) * time.Minute,
		MaxBackwardScanTime:        backwardHours,
		MaxForwardScanTime:         forwardHours,
		DisableSlowScanRestart:     conf.Directsearch.DisableSlowScanRestart,
		SpeedMeasurementLines:      uint(conf.Directsearch.SpeedMeasurementLines),
		SlowConnectionThreshold:    conf.Directsearch.SlowConnectionThreshold,
		NzbCompletionCheckInterval: time.Duration(conf.Directsearch.NzbCompletionCheckInterval) * time.Millisecond,
		LinesChannelSize:           uint(conf.Directsearch.LinesChannelSize),
	}
	err = directSearch.SetConfig(directSearchConfig)
	if err != nil {
		return fmt.Errorf("failed to set direct search config: %v", err)
	}

	// start debug log listener
	go func() {
		for {
			select {
			case <-directSearchCtx.Done():
				return
			case debugLog, ok := <-directSearch.Log:
				if !ok {
					return
				}
				Log.Debug("nntpFastDirectSearch: %s", debugLog)
			}
		}
	}()

	// iterate over groups
	var searchInGroupError error
	for i, group := range args.Groups {
		if i > 0 && conf.Directsearch.FirstGroupOnly && searchInGroupError == nil {
			Log.Info("Skipping other groups based on config settings.")
			return nil
		}
		Log.Info("Searching in group '%s' ...", group)

		var nzbFiles []*nzbparser.Nzb
		nzbFiles, searchInGroupError = searchInGroup(group)
		if searchInGroupError != nil {
			Log.Error(searchInGroupError.Error())
			continue
		}
		if len(nzbFiles) == 0 {
			Log.Warn("No result found in group '%s'", group)
			continue
		}
		for _, nzb := range nzbFiles {
			nzbparser.MakeUnique(nzb)
			nzbparser.ScanNzbFile(nzb)
			sort.Sort(nzb.Files)
			for id := range nzb.Files {
				sort.Sort(nzb.Files[id].Segments)
			}
			processResult(nzb, name)
		}
	}
	return nil
}

func searchInGroup(group string) ([]*nzbparser.Nzb, error) {

	// switch to group
	if err := directSearch.SwitchToGroup(group); err != nil {
		return nil, fmt.Errorf("failed to switch to group '%s': %v", group, err)
	}

	// scan for start message
	Log.Info("Scanning for start message")
	startMessage, err := scanForStartMessage()
	if err != nil {
		return nil, fmt.Errorf("failed to scan for start message: %v", err)
	}
	Log.Info("Start message ID set to: %s - Date: %s", FormatNumberWithApostrophe(startMessage.MessageID), startMessage.Date.Local().Format("02.01.2006 15:04 MST"))

	// start peak rate measurement
	Log.Debug("Starting peak rate measurement.")
	ticker := time.NewTicker(1000 * time.Millisecond)
	peakMessagesPerSecond := uint64(0)
	peakBytesPerSecond := uint64(0)
	peakRatesCtx, stopPeakRates := context.WithCancel(context.Background())
	var peakRatesWg sync.WaitGroup
	var stopPeakRateMeasurement = func() {
		ticker.Stop()
		stopPeakRates()
		peakRatesWg.Wait()
	}
	peakRatesWg.Go(func() {
		measurePeakRates(peakRatesCtx, ticker, &peakMessagesPerSecond, &peakBytesPerSecond)
	})

	// scan messages for header
	Log.Info("Scanning messages")
	startTime := time.Now()
	nzbFiles, err := scanForHeader(startMessage)
	// stop peak rate measurement and display rates
	stopPeakRateMeasurement()
	// calculate duration
	duration := time.Since(startTime)
	formattedDuration := fmt.Sprintf("%02dm %02ds %03dms", int(duration/time.Minute), int((duration%time.Minute)/time.Second), int((duration%time.Second)/time.Millisecond))
	// get lines read
	linesRead := directSearch.GetLinesRead()
	formattedLinesRead := FormatNumberWithApostrophe(uint(linesRead))
	// calculate average rates (guard against zero duration)
	var averageMessagesPerSecond uint64
	var averageBytesPerSecond uint64
	if duration.Milliseconds() > 0 {
		averageMessagesPerSecond = uint64((float64(linesRead) / float64(duration.Milliseconds()) * 1000))
		averageBytesPerSecond = uint64((float64(directSearch.GetBytesRead()) / float64(duration.Milliseconds())) * 1000)
	}
	formattedAverageMessagesPerSecond := FormatNumberWithApostrophe(uint(averageMessagesPerSecond))
	// calculate average Mbit/s
	averageMbitPerSecond := float64(averageBytesPerSecond) * 8 / 1000000
	// calculate peake messages per second
	var formatedPeakMessagesPerSecond string
	if peakMessagesPerSecond < averageMessagesPerSecond {
		formatedPeakMessagesPerSecond = formattedAverageMessagesPerSecond
	} else {
		formatedPeakMessagesPerSecond = FormatNumberWithApostrophe(uint(peakMessagesPerSecond))
	}
	// calculate peak Mbit/s
	var peakMbitPerSecond float64
	if peakBytesPerSecond < averageBytesPerSecond {
		peakMbitPerSecond = float64(averageBytesPerSecond) * 8 / 1000000
	} else {
		peakMbitPerSecond = float64(peakBytesPerSecond) * 8 / 1000000
	}
	Log.Info("Scan completed in %s with %s messages processed", formattedDuration, formattedLinesRead)
	Log.Info("Average rate: %s messages/s / %.2f Mbit/s", formattedAverageMessagesPerSecond, averageMbitPerSecond)
	Log.Info("Peak rate:    %s messages/s / %.2f Mbit/s", formatedPeakMessagesPerSecond, peakMbitPerSecond)
	fmt.Println()
	if err != nil {
		return nil, fmt.Errorf("failed to scan messages: %v", err)
	}

	return nzbFiles, nil
}

func scanForStartMessage() (nntpFastDirectSearch.StartMessageScannerResult, error) {

	maxIterations := directSearch.MaxStartMessageScannerIterations

	// setup progress bar
	bar := progressbar.NewOptions(int(maxIterations),
		progressbar.OptionSetDescription("   Scanning ... "),
		progressbar.OptionSetRenderBlankState(true),
		progressbar.OptionThrottle(time.Millisecond*100),
		progressbar.OptionShowElapsedTimeOnFinish(),
		progressbar.OptionUseANSICodes(conf.Directsearch.UseANSICodes),
	)
	iterationFunc := func() {
		bar.Add(1)
	}

	// scan for start message
	startMessage, err := directSearch.StartMessageScanner(startDate, iterationFunc)
	bar.Finish()
	fmt.Println()
	if err != nil {
		return startMessage, err
	}
	return startMessage, nil
}

func scanForHeader(startMessage nntpFastDirectSearch.StartMessageScannerResult) ([]*nzbparser.Nzb, error) {

	maxIterations := int(directSearch.EstimatedMaxMessagesToScan.Load())

	// setup progress bar
	progressbarOptions := []progressbar.Option{
		progressbar.OptionSetDescription("   Scanning ... "),
		progressbar.OptionSetRenderBlankState(true),
		progressbar.OptionThrottle(time.Millisecond * 100),
		progressbar.OptionShowElapsedTimeOnFinish(),
		progressbar.OptionUseANSICodes(conf.Directsearch.UseANSICodes),
	}
	if conf.Directsearch.ShowCounter {
		progressbarOptions = append(progressbarOptions, progressbar.OptionShowCount())
	}
	bar := progressbar.NewOptions(maxIterations, progressbarOptions...)
	iterationFunc := func() {
		bar.Add(1)
		bar.ChangeMax(int(directSearch.EstimatedMaxMessagesToScan.Load()))
	}

	// scan for header
	nzbFiles, err := directSearch.MessageScanner(args.Header, startMessage, iterationFunc)
	bar.ChangeMax64(int64(directSearch.GetLinesRead()))
	bar.Finish()
	fmt.Println()
	if err != nil {
		return []*nzbparser.Nzb{nzbFiles}, err
	}

	return []*nzbparser.Nzb{nzbFiles}, nil
}

func measurePeakRates(ctx context.Context, ticker *time.Ticker, peakMessagesPerSecond *uint64, peakBytesPerSecond *uint64) {
	var lastMessages uint64
	var lastBytes uint64
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			currentMessages := directSearch.GetLinesRead()
			currentBytes := directSearch.GetBytesRead()
			messagesThisSecond := currentMessages - lastMessages
			bytesThisSecond := currentBytes - lastBytes
			if messagesThisSecond > *peakMessagesPerSecond {
				*peakMessagesPerSecond = messagesThisSecond
			}
			if bytesThisSecond > *peakBytesPerSecond {
				*peakBytesPerSecond = bytesThisSecond
			}
			lastMessages = currentMessages
			lastBytes = currentBytes
		}
	}
}

func acquireLock() (*fslock.Lock, error) {
	lockFileName := "directSearch.lock"
	// include the uid so the lock file does not collide with one created
	// by another user in the shared temp dir
	if u, err := user.Current(); err == nil && u.Uid != "" {
		lockFileName = fmt.Sprintf("directSearch-%s.lock", u.Uid)
	}
	lockFilePath := filepath.Join(tempPath, lockFileName)
	lock := fslock.New(lockFilePath)
	err := lock.TryLock()
	if err == nil {
		return lock, nil
	}
	if !errors.Is(err, fslock.ErrLocked) {
		return nil, err
	}
	Log.Warn("Another instance of the direct search is already running. Waiting for lock to be released...")
	err = lock.Lock()
	if err != nil {
		return nil, err
	}
	return lock, nil
}
