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
		if err := migrateDarwinConfig(legacyConfFile, confFile); err != nil {
			Log.Error("Error migrating config file from %s to %s: %s", legacyConfFile, confFile, err.Error())
			exit(1)
		}
	}
}

func migrateDarwinConfig(oldPath string, newPath string) error {
	if _, err := os.Stat(newPath); err == nil {
		if _, oldErr := os.Stat(oldPath); oldErr == nil {
			Log.Info("Removing migrated config file from old location %s", oldPath)
			return os.Remove(oldPath)
		} else if !errors.Is(oldErr, os.ErrNotExist) {
			return oldErr
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	data, err := os.ReadFile(oldPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	Log.Info("Old config file detected. Moving config file from %s to %s", oldPath, newPath)
	if err := os.WriteFile(newPath, data, 0600); err != nil {
		return err
	}
	if err := os.Remove(oldPath); err != nil {
		return err
	}
	return nil
}
