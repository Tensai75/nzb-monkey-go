package main

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"regexp"
	"strings"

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
	logFile                 *os.File
	logger                  *log.Logger
	passwordFilenamePattern = regexp.MustCompile(`(?s)\{\{.*\}\}`)
	Log                     = Logger{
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
	// Sanitize once for both terminal output and persistent logs. This also
	// covers file errors and cleanup messages containing older {{password}} names.
	message := redactLogText(fmt.Sprintf(logText, vars...))

	// init logger if nil
	if args.Debug && logFile == nil {
		initLogger(logFilePath)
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

func redactLogText(message string) string {
	var replacements []string
	if args.Nzblnk != "" {
		replacements = append(replacements, args.Nzblnk, "[redacted]")
	}
	if args.Password != "" {
		replacements = append(replacements,
			url.QueryEscape(args.Password), "[redacted]",
			url.PathEscape(args.Password), "[redacted]",
			args.Password, "[redacted]")
	}
	if len(replacements) > 0 {
		message = strings.NewReplacer(replacements...).Replace(message)
	}
	return passwordFilenamePattern.ReplaceAllString(message, "{{[redacted]}}")
}

func initLogger(file string) {
	var err error
	if logFile, err = os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0666); err == nil {
		logger = log.New(logFile, "", log.Ldate|log.Ltime)
		logger.Printf("INFO: %s %s started", appName, appVersion)
	} else {
		color.Set(color.FgRed)
		fmt.Printf("   ERROR: Fatal error while opening log file '%s': %s\n", file, err.Error())
		color.Unset()
		exit(1)
	}
}

func logClose() {
	// clean up
	if logFile != nil {
		logFile.Close()
	}
}
