package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetConfPathUsesApplicationSupportAndMigratesLegacyConfig(t *testing.T) {
	originalHomePath := homePath
	originalAppPath := appPath
	originalConfigArg := args.Config
	originalConfPath := confPath
	originalLogFilePath := logFilePath
	t.Cleanup(func() {
		homePath = originalHomePath
		appPath = originalAppPath
		args.Config = originalConfigArg
		confPath = originalConfPath
		logFilePath = originalLogFilePath
	})

	homePath = filepath.Join(t.TempDir(), "home")
	appPath = filepath.Join(t.TempDir(), "NZBMonkeyGo.app", "Contents", "MacOS")
	args.Config = ""
	if err := os.MkdirAll(appPath, 0755); err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(appPath, "config.txt")
	wantConfig := []byte("[GENERAL]\ntarget = EXECUTE\n")
	if err := os.WriteFile(legacyPath, wantConfig, 0600); err != nil {
		t.Fatal(err)
	}

	setConfPath()

	wantPath := filepath.Join(homePath, "Library", "Application Support", "nzb-monkey-go", "config.txt")
	if confPath != wantPath {
		t.Fatalf("confPath = %q, want %q", confPath, wantPath)
	}
	gotConfig, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("reading migrated config: %v", err)
	}
	if string(gotConfig) != string(wantConfig) {
		t.Fatalf("migrated config = %q, want %q", gotConfig, wantConfig)
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("legacy config still exists or stat failed: %v", err)
	}
	wantLogPath := filepath.Join(homePath, "Library", "Logs", "nzb-monkey-go.log")
	if logFilePath != wantLogPath {
		t.Fatalf("logFilePath = %q, want %q", logFilePath, wantLogPath)
	}
}

func TestSetConfPathHonorsExplicitConfig(t *testing.T) {
	originalHomePath := homePath
	originalConfigArg := args.Config
	originalConfPath := confPath
	originalLogFilePath := logFilePath
	t.Cleanup(func() {
		homePath = originalHomePath
		args.Config = originalConfigArg
		confPath = originalConfPath
		logFilePath = originalLogFilePath
	})

	homePath = t.TempDir()
	args.Config = filepath.Join("relative", "config.txt")
	setConfPath()

	if confPath != filepath.Clean(args.Config) {
		t.Fatalf("confPath = %q, want %q", confPath, filepath.Clean(args.Config))
	}
}

func TestMigrateDarwinConfigRemovesLegacyFileWhenDestinationExists(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old-config.txt")
	newPath := filepath.Join(dir, "new-config.txt")
	if err := os.WriteFile(oldPath, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := migrateDarwinConfig(oldPath, newPath); err != nil {
		t.Fatalf("migrateDarwinConfig() error = %v", err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("legacy config still exists or stat failed: %v", err)
	}
	data, err := os.ReadFile(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new" {
		t.Fatalf("destination was overwritten: %q", data)
	}
}
