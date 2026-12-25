package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/acarl005/stripansi"
	"github.com/fatih/color"
)

type Logger struct {
	Error func(string, ...interface{})
	Warn  func(string, ...interface{})
	Info  func(string, ...interface{})
	Succ  func(string, ...interface{})
	Debug func(string, ...interface{})
}

// global error logger variables
var (
	loggerFile *os.File
	// starts as a discard logger so writes before initialization or after
	// close (e.g. from the signal handler during shutdown) never panic
	logger = log.New(io.Discard, "", 0)
	// loggerMu synchronizes initialization, close and the publication of the
	// logger variables; without it a shutdown during the first log write
	// races with the lazy initialization
	loggerMu  sync.Mutex
	logClosed bool
	Log       = Logger{
		Error: logError,
		Warn:  logWarn,
		Info:  logInfo,
		Succ:  logSuccess,
		Debug: logDebug,
	}
)

// error logger function
func logError(logText string, vars ...interface{}) {
	logEntry("error", logText, vars...)
}

func logWarn(logText string, vars ...interface{}) {
	logEntry("warn", logText, vars...)
}

func logInfo(logText string, vars ...interface{}) {
	logEntry("info", logText, vars...)
}

func logSuccess(logText string, vars ...interface{}) {
	logEntry("success", logText, vars...)
}

func logDebug(logText string, vars ...interface{}) {
	logEntry("debug", logText, vars...)
}

func logEntry(logType string, logText string, vars ...interface{}) {
	message := fmt.Sprintf(logText, vars...)

	// init logger once if debug is enabled
	if args.Debug {
		ensureLogger()
	}

	// log error
	if logType == "error" {
		if args.Debug {
			logger.Printf("ERROR: %s\n", stripansi.Strip(strings.Trim(message, "\n")))
		}
		color.Set(color.FgRed)
		fmt.Printf("   ERROR:    %s\n", message)
		color.Unset()
	}

	// log warn
	if logType == "warn" {
		if args.Debug {
			logger.Printf("WARNING: %s\n", stripansi.Strip(strings.Trim(message, "\n")))
		}
		color.Set(color.FgYellow)
		fmt.Printf("   WARNING:  %s\n", message)
		color.Unset()
	}

	// log info
	if logType == "info" {
		if args.Debug {
			logger.Printf("INFO: %s\n", stripansi.Strip(strings.Trim(message, "\n")))
		}
		fmt.Printf("   %s\n", message)
	}

	// log success
	if logType == "success" {
		if args.Debug {
			logger.Printf("SUCCESS: %s\n", stripansi.Strip(strings.Trim(message, "\n")))
		}
		color.Set(color.FgGreen)
		fmt.Printf("   SUCCESS:  %s\n", message)
		color.Unset()
	}

	// log debug
	if logType == "debug" && args.Debug {
		logger.Printf("DEBUG: %s\n", stripansi.Strip(strings.Trim(message, "\n")))
	}

}

func initLogger(file string) {
	var err error
	// Make sure path to log file exists
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		color.Set(color.FgRed)
		fmt.Printf("   ERROR: Fatal error while creating log file directory '%s': %s\n", filepath.Dir(file), err.Error())
		color.Unset()
		exit(1)
	}
	if loggerFile, err = os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0666); err == nil {
		logger = log.New(loggerFile, "", log.Ldate|log.Ltime)
		logger.Printf("INFO: %s %s started", appName, appVersion)
	} else {
		color.Set(color.FgRed)
		fmt.Printf("   ERROR: Fatal error while opening log file '%s': %s\n", file, err.Error())
		color.Unset()
		exit(1)
	}
}

// ensureLogger initializes the log file on first use. The mutex makes the
// nil check and the initialization atomic, so two concurrent first writers
// cannot both open the file (leaking one handle) or race on the variables.
func ensureLogger() {
	loggerMu.Lock()
	defer loggerMu.Unlock()
	if loggerFile == nil && !logClosed {
		initLogger(logFile)
	}
}

func logClose() {
	// clean up
	loggerMu.Lock()
	defer loggerMu.Unlock()
	logClosed = true
	if loggerFile != nil {
		loggerFile.Close()
	}
}
