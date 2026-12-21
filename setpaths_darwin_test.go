package main

import (
	"path/filepath"
	"testing"
)

func TestSetPathsUsesDefaultPaths(t *testing.T) {
	originalAppPath, originalHomePath := appPath, homePath
	originalConfigArg, originalConfFile, originalLogFile := args.Config, confFile, logFile
	t.Cleanup(func() {
		appPath, homePath = originalAppPath, originalHomePath
		args.Config, confFile, logFile = originalConfigArg, originalConfFile, originalLogFile
	})

	appPath = t.TempDir()
	homePath = t.TempDir()
	args.Config = ""
	setPaths()
	setConfPath()

	wantConfFile := filepath.Join(homePath, "Library", "Application Support", "nzb-monkey-go", "config.txt")
	if confFile != wantConfFile {
		t.Errorf("confFile = %q, want %q", confFile, wantConfFile)
	}
	wantLogFile := filepath.Join(homePath, "Library", "Logs", "nzb-monkey-go.log")
	if logFile != wantLogFile {
		t.Errorf("logFile = %q, want %q", logFile, wantLogFile)
	}
}

func TestSetConfPathHonorsExplicitConfig(t *testing.T) {
	originalConfigArg, originalConfFile := args.Config, confFile
	t.Cleanup(func() {
		args.Config, confFile = originalConfigArg, originalConfFile
	})

	args.Config = filepath.Join("relative", "nested") + string(filepath.Separator) + ".." + string(filepath.Separator) + "config.txt"
	setConfPath()

	want := filepath.Join("relative", "config.txt")
	if confFile != want {
		t.Fatalf("confFile = %q, want %q", confFile, want)
	}
}
