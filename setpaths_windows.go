package main

import (
	"path/filepath"
)

func setPaths() {
	// set log file path
	var logFileName = "logfile.txt"
	var logFileDir = appPath
	logFile = filepath.Join(logFileDir, logFileName)

	// set config file path
	var confFileName = "config.txt"
	var confFileDir = appPath
	confFile = filepath.Join(confFileDir, confFileName)
}

func setConfPath() {
	if args.Config != "" {
		// use config file from arguments if provided
		confFile = filepath.Clean(args.Config)
	}
}
