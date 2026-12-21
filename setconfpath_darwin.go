package main

import (
	"errors"
	"os"
	"path/filepath"
)

var logFileName = "nzb-monkey-go.log"
var logFilePath string

var confPath string

func setConfPath() {
	confDir := filepath.Join(homePath, "Library", "Application Support", "nzb-monkey-go")
	confFile := filepath.Join(confDir, "config.txt")
	logFilePath = filepath.Join(homePath, "Library", "Logs", logFileName)

	if args.Config != "" {
		// use config file from arguments if provided
		confPath = filepath.Clean(args.Config)
	} else {
		confPath = confFile
		if err := os.MkdirAll(confDir, 0700); err != nil {
			Log.Error("Error creating config dir %s: %s", confDir, err.Error())
			exit(1)
		}

		legacyConfFile := filepath.Join(appPath, "config.txt")
		migrated, err := migrateDarwinConfig(legacyConfFile, confFile)
		if err != nil {
			Log.Error("Error migrating config file from %s to %s: %s", legacyConfFile, confFile, err.Error())
			exit(1)
		}
		if migrated {
			Log.Info("Configuration migrated successfully.")
		}
	}
}

func migrateDarwinConfig(oldPath string, newPath string) (bool, error) {
	if _, err := os.Stat(newPath); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	data, err := os.ReadFile(oldPath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	Log.Info("Old config file detected. Copying config file from %s to %s", oldPath, newPath)
	if err := os.WriteFile(newPath, data, 0600); err != nil {
		return false, err
	}
	if err := os.Remove(oldPath); err != nil {
		Log.Warn("Could not delete the legacy config file %s: %s. Please delete this file manually.", oldPath, err.Error())
	}
	return true, nil
}
