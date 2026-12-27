package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckForConfigPreservesExistingFile(t *testing.T) {
	originalConfFile := confFile
	t.Cleanup(func() { confFile = originalConfFile })
	confFile = filepath.Join(t.TempDir(), "config.txt")
	want := []byte("existing configuration")
	if err := os.WriteFile(confFile, want, 0600); err != nil {
		t.Fatal(err)
	}

	checkForConfig()

	got, err := os.ReadFile(confFile)
	if err != nil || string(got) != string(want) {
		t.Fatalf("config = %q, error = %v; want %q", got, err, want)
	}
}

func TestCheckForConfigCreatesDefaultInMissingDirectory(t *testing.T) {
	originalConfFile, originalLog := confFile, Log
	t.Cleanup(func() { confFile, Log = originalConfFile, originalLog })
	confFile = filepath.Join(t.TempDir(), "missing", "config.txt")
	stop := &struct{}{}
	Log.Succ = func(string, ...interface{}) { panic(stop) }

	func() {
		defer func() {
			if recovered := recover(); recovered != stop {
				t.Fatalf("checkForConfig stopped with %v, want config-created marker", recovered)
			}
		}()
		checkForConfig()
	}()

	got, err := os.ReadFile(confFile)
	if err != nil || string(got) != defaultConfig() {
		t.Fatalf("default config = %q, error = %v", got, err)
	}
}
