package main

import (
	"errors"
	"os"
	"path/filepath"
)

func migrateConfigFile(oldPath string, newPath string) {
	migrationFailed := func(err error) {
		Log.Error("Error migrating config file from %s to %s: %s", oldPath, newPath, err.Error())
		exit(1)
	}

	if _, err := os.Stat(newPath); err == nil {
		return
	} else if !errors.Is(err, os.ErrNotExist) {
		migrationFailed(err)
		return
	}

	data, err := os.ReadFile(oldPath)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		migrationFailed(err)
		return
	}

	Log.Info("Old config file detected. Copying config file from %s to %s", oldPath, newPath)
	// Make sure path to new config file exists
	if err := os.MkdirAll(filepath.Dir(newPath), 0700); err != nil {
		migrationFailed(err)
		return
	}
	if err := os.WriteFile(newPath, data, 0600); err != nil {
		migrationFailed(err)
		return
	}
	if err := os.Remove(oldPath); err != nil {
		Log.Warn("Could not delete the legacy config file %s: %s. Please delete this file manually.", oldPath, err.Error())
	}
	Log.Info("Configuration migrated successfully.")
}
