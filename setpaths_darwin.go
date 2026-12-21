package main

import (
	"path/filepath"
)

func setPaths() {
	// set log file path
	var logFileName = "nzb-monkey-go.log"
	var logFileDir = filepath.Join(homePath, "Library", "Logs")
	logFile = filepath.Join(logFileDir, logFileName)

	// set config file path
	var confFileName = "config.txt"
	var confFileDir = filepath.Join(homePath, "Library", "Application Support", "nzb-monkey-go")
	confFile = filepath.Join(confFileDir, confFileName)
}

func setConfPath() {
	// set config file path from arguments if provided
	if args.Config != "" {
		confFile = filepath.Clean(args.Config)
		return
	}

	legacyConfFile := filepath.Join(appPath, "config.txt")
	migrateConfigFile(legacyConfFile, confFile)
}
