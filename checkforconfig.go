package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/skratchdot/open-golang/open"
)

func checkForConfig() {

	stat, err := os.Stat(confFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		Log.Error("Unable to access configuration file '%s': %s", confFile, err.Error())
		exit(1)
	}
	if err == nil && stat.IsDir() {
		Log.Error("Configuration file '%s' is a directory", confFile)
		exit(1)
	}

	if errors.Is(err, os.ErrNotExist) {

		fmt.Println()
		Log.Warn("Configuration file '%s' not found. Creating configuration file ...", confFile)
		// Make sure the configuration file directory exists
		if err := os.MkdirAll(filepath.Dir(confFile), 0700); err != nil {
			Log.Error("Error creating configuration file directory: %s", err.Error())
			exit(1)
		}
		defaultConfig := []byte(defaultConfig())
		if err := os.WriteFile(confFile, defaultConfig, 0600); err != nil {
			Log.Error("Error creating configuration file: %s", err.Error())
			exit(1)
		} else {
			Log.Succ("Configuration file '%s' successfully created. Please edit default values.", confFile)
			if err := open.Run(confFile); err != nil {
				Log.Warn("Unable to open configuration file: %s", err.Error())
			}
		}

		fmt.Println()
		Log.Info("Registering the 'nzblnk' URL protocol ...")

		registerProtocol()

	}
}
