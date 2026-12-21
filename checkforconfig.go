package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/skratchdot/open-golang/open"
)

func checkForConfig() {

	if _, err := os.Stat(confFile); errors.Is(err, os.ErrNotExist) {

		fmt.Println()
		Log.Warn("Configuration file '%s' not found. Creating configuration file ...", confFile)
		// Make sure the configuration file directory exists
		if err := os.MkdirAll(filepath.Dir(confFile), 0700); err != nil {
			Log.Error("Error creating configuration file directory: %s", err.Error())
			exit(1)
		}
		defaultConfig := []byte(defaultConfig())
		if err := os.WriteFile(confFile, defaultConfig, 0644); err != nil {
			Log.Error("Error creating configuration file: %s", err.Error())
			exit(1)
		} else {
			Log.Succ("Configuration file '%s' successfully created. Please edit default values.", confFile)
			open.Run(confFile)
		}

		fmt.Println()
		Log.Info("Registering the 'nzblnk' URL protocol ...")

		registerProtocol()

	}
}
