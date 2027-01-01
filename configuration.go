package main

import (
	"sort"
	"strconv"
	"strings"

	"gopkg.in/ini.v1"
)

type General struct {
	Target          string   `ini:"target"`
	Targets         []string `ini:"-"`
	Categorize      string   `ini:"categorize"`
	SuccessWaitTime int      `ini:"success_wait_time"`
	ErrorWaitTime   int      `ini:"error_wait_time"`
	Debug           bool     `ini:"debug"`
}

type Execute struct {
	Passtofile      bool   `ini:"passtofile"`
	Passtoclipboard bool   `ini:"passtoclipboard"`
	Nzbsavepath     string `ini:"nzbsavepath"`
	Category_folder bool   `ini:"category_folder"`
	Dontexecute     bool   `ini:"dontexecute"`
	SaveAsZip       bool   `ini:"save_as_zip"`
	CleanUpEnable   bool   `ini:"clean_up_enable"`
	CleanUpMaxAge   int    `ini:"clean_up_max_age"`
}

type SABnzbd struct {
	Host              string `ini:"host"`
	Port              int    `ini:"port"`
	Ssl               bool   `ini:"ssl"`
	SkipCheck         bool   `ini:"skip_check"`
	Nzbkey            string `ini:"nzbkey"`
	BasicauthUsername string `ini:"basicauth_username"`
	BasicauthPassword string `ini:"basicauth_password"`
	Basepath          string `ini:"basepath"`
	Category          string `ini:"category"`
	Addpaused         bool   `ini:"addpaused"`
	Compression       string `ini:"compression"`
	Timeout           int    `ini:"timeout"`
}

type NZBGet struct {
	Host              string `ini:"host"`
	Port              int    `ini:"port"`
	Ssl               bool   `ini:"ssl"`
	SkipCheck         bool   `ini:"skip_check"`
	BasicauthUsername string `ini:"user"`
	BasicauthPassword string `ini:"pass"`
	Basepath          string `ini:"basepath"`
	Category          string `ini:"category"`
	Addpaused         bool   `ini:"addpaused"`
	Timeout           int    `ini:"timeout"`
}

type SynologyDS struct {
	Host              string `ini:"host"`
	Port              int    `ini:"port"`
	Ssl               bool   `ini:"ssl"`
	SkipCheck         bool   `ini:"skip_check"`
	Username          string `ini:"user"`
	Password          string `ini:"pass"`
	BasicauthUsername string
	BasicauthPassword string
	Basepath          string `ini:"basepath"`
	Timeout           int    `ini:"timeout"`
}

type NZBcheck struct {
	SkipFailed                bool    `ini:"skip_failed"`
	MaxMissingSegmentsPercent float64 `ini:"max_missing_segments_percent"`
	MaxMissingFiles           int     `ini:"max_missing_files"`
	BestNZB                   bool    `ini:"best_nzb"`
}

type CategorySettings struct {
	name  string
	regex string
}

type Indexer struct {
	UseDate                  bool `ini:"use_date"`
	DateRange                int  `ini:"date_range"`
	MergeSamePosterResults   bool `ini:"merge_same_poster_results"`
	PromptForMultipleResults bool `ini:"prompt_for_multiple_results"`
}

type Easynews struct {
	Username          string `ini:"username"`
	Password          string `ini:"password"`
	SubjectSearchOnly bool   `ini:"subject_search_only"`
	OldestResult      bool   `ini:"oldest_result"`
}

type NZBKing struct {
	Username string `ini:"username"`
	Password string `ini:"password"`
}

type DirectSearch struct {
	Host                         string  `ini:"host"`
	Port                         int     `ini:"port"`
	SSL                          bool    `ini:"ssl"`
	SkipCheck                    bool    `ini:"skip_check"`
	Username                     string  `ini:"username"`
	Password                     string  `ini:"password"`
	Connections                  int     `ini:"connections"`
	Hours                        int     `ini:"hours"`
	ForwardHours                 int     `ini:"forward_hours"`
	Step                         int     `ini:"step"`
	OverviewTimeout              int     `ini:"overview_timeout"`
	OverviewRetries              int     `ini:"overview_retries"`
	Skip                         bool    `ini:"skip"`
	FirstGroupOnly               bool    `ini:"first_group_only"`
	UseANSICodes                 bool    `ini:"use_ansi_codes"`
	ShowCounter                  bool    `ini:"show_counter"`
	OneInstanceOnly              bool    `ini:"one_instance_only"`
	StartMessageScannerStep      int     `ini:"startmessage_scanner_step"`
	StartMessageScannerTolerance int     `ini:"startmessage_scanner_tolerance"`
	DisableSlowScanRestart       bool    `ini:"disable_slow_connection_detection"`
	SpeedMeasurementLines        int     `ini:"speed_measurement_lines"`
	SlowConnectionThreshold      float64 `ini:"slow_connection_threshold"`
	NzbCompletionCheckInterval   int     `ini:"nzb_completion_check_interval"`
	LinesChannelSize             int     `ini:"lines_channel_size"`
}

// configuration structure
type Configuration struct {
	General       General            `ini:"GENERAL"`
	Execute       Execute            `ini:"EXECUTE"`
	Sabnzbd       SABnzbd            `ini:"SABNZBD"`
	Nzbget        NZBGet             `ini:"NZBGET"`
	Synologyds    SynologyDS         `ini:"SYNOLOGYDLS"`
	Nzbcheck      NZBcheck           `ini:"NZBCheck"`
	Categories    []CategorySettings `ini:"-"` // will hold the categories regex patterns
	Searchengines []string           `ini:"-"` // will hold the search engines
	Indexer       Indexer            `ini:"INDEXER"`
	Easynews      Easynews           `ini:"EASYNEWS"`
	Nzbking       NZBKing            `ini:"NZBKING"`
	Directsearch  DirectSearch       `ini:"DIRECTSEARCH"`
}

// global configuration variable
var (
	conf Configuration
)

func loadConfig() {

	conf = Configuration{
		Directsearch: DirectSearch{
			SkipCheck:                    true, // must stay aligned with the previous behavior of never verifying the certificate.
			Connections:                  20,
			Hours:                        12,
			ForwardHours:                 12,
			Step:                         20000,
			OverviewTimeout:              5,
			OverviewRetries:              3,
			Skip:                         true,
			FirstGroupOnly:               false,
			UseANSICodes:                 true,
			ShowCounter:                  true,
			OneInstanceOnly:              true, // Default must stay aligned with the generated config's one_instance_only value.
			StartMessageScannerStep:      500,
			StartMessageScannerTolerance: 30,
			SpeedMeasurementLines:        200,
			SlowConnectionThreshold:      0.5,
			NzbCompletionCheckInterval:   250,  // default to 1000 milliseconds
			LinesChannelSize:             1000, // default to 10000
		},
	}

	// load the configuration file
	iniOption := ini.LoadOptions{
		IgnoreInlineComment: true,
	}
	cfg, err := ini.LoadSources(iniOption, confFile)
	if err != nil {
		Log.Error("Unable to load configuration file '%s': %s", confFile, err.Error())
		exit(1)
	}

	// parse the configuration file into the conf struct
	err = cfg.MapTo(&conf)
	if err != nil {
		Log.Error("Unable to parse configuration file: %s", err.Error())
		exit(1)
	}

	// check if Success_wait_time and Error_wait_time are set in the configuration file
	generalSection := cfg.Section("GENERAL")
	if generalSection.HasKey("success_wait_time") {
		conf.General.SuccessWaitTime, err = generalSection.Key("success_wait_time").Int()
		if err != nil {
			Log.Warn("Invalid value for success_wait_time in configuration file: %s", generalSection.Key("success_wait_time").Value())
			conf.General.SuccessWaitTime = 3
		}
	} else {
		conf.General.SuccessWaitTime = 3
	}
	if generalSection.HasKey("error_wait_time") {
		conf.General.ErrorWaitTime, err = generalSection.Key("error_wait_time").Int()
		if err != nil {
			Log.Warn("Invalid value for error_wait_time in configuration file: %s", generalSection.Key("error_wait_time").Value())
			conf.General.ErrorWaitTime = 10
		}
	} else {
		conf.General.ErrorWaitTime = 10
	}

	// load categories
	if cfg.HasSection("CATEGORIZER") {
		for _, key := range cfg.Section("CATEGORIZER").Keys() {
			conf.Categories = append(conf.Categories, struct {
				name  string
				regex string
			}{name: key.Name(), regex: key.Value()})
		}
	}

	// load searchengines
	searchengines := make(map[string]int)
	if cfg.HasSection("SEARCHENGINES") {
		for _, key := range cfg.Section("SEARCHENGINES").Keys() {
			if _, ok := searchEngines[key.Name()]; ok {
				value, err := strconv.Atoi(key.Value())
				if err != nil {
					Log.Warn("Unknown value for searchengine '%s' in configuration file: %s", key.Name(), key.Value())
				} else {
					if value != 0 {
						searchengines[key.Name()] = value
					}
				}
			} else {
				if key.Name() == "binsearch_alternative" || key.Name() == "nzbindex_beta" {
					Log.Warn("Searchengine '%s' is no longer available", key.Name())
				} else {
					Log.Warn("Unknown searchengine '%s' in configuration file", key.Name())
				}
			}
		}
		if len(searchengines) == 0 {
			Log.Error("No searchengine set in configuration file")
			exit(1)
		}
		// sort the searchengines
		engines := make([]string, 0, len(searchengines))
		for engine := range searchengines {
			engines = append(engines, engine)
		}
		sort.SliceStable(engines, func(i, j int) bool {
			if searchengines[engines[i]] != searchengines[engines[j]] {
				return searchengines[engines[i]] < searchengines[engines[j]]
			}
			return engines[i] < engines[j]
		})
		// add the searchengines to the config
		conf.Searchengines = engines
	} else {
		Log.Error("No SEARCHENGINES section in configuration file")
		exit(1)
	}

	// check debug parameter
	if !args.Debug {
		args.Debug = conf.General.Debug
	}

	// check target parameter
	for target := range strings.SplitSeq(conf.General.Target, ",") {
		target = strings.TrimSpace(target)
		if target == "" {
			continue
		}
		if _, ok := targets[target]; ok {
			conf.General.Targets = append(conf.General.Targets, target)
		} else {
			Log.Warn("Undefined target '%s'", target)
		}
	}
	if len(conf.General.Targets) == 0 {
		Log.Error("Configuration error: no valid targets")
		exit(1)
	}
}
