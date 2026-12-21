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
	gotLegacy, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatalf("reading legacy config: %v", err)
	}
	if string(gotLegacy) != string(wantConfig) {
		t.Fatalf("legacy config changed = %q, want %q", gotLegacy, wantConfig)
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

func TestMigrateDarwinConfigCopiesLegacyFile(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old-config.txt")
	newPath := filepath.Join(dir, "new-config.txt")
	want := []byte("old")
	if err := os.WriteFile(oldPath, want, 0600); err != nil {
		t.Fatal(err)
	}

	migrated, err := migrateDarwinConfig(oldPath, newPath)
	if err != nil {
		t.Fatalf("migrateDarwinConfig() error = %v", err)
	}
	if !migrated {
		t.Fatal("migrateDarwinConfig() did not report a successful migration")
	}
	got, err := os.ReadFile(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("migrated config = %q, want %q", got, want)
	}
	legacy, err := os.ReadFile(oldPath)
	if err != nil {
		t.Fatalf("reading legacy config: %v", err)
	}
	if string(legacy) != string(want) {
		t.Fatalf("legacy config changed = %q, want %q", legacy, want)
	}
}

func TestMigrateDarwinConfigPreservesLegacyFileWhenDestinationExists(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old-config.txt")
	newPath := filepath.Join(dir, "new-config.txt")
	if err := os.WriteFile(oldPath, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}

	migrated, err := migrateDarwinConfig(oldPath, newPath)
	if err != nil {
		t.Fatalf("migrateDarwinConfig() error = %v", err)
	}
	if migrated {
		t.Fatal("migrateDarwinConfig() migrated an existing destination")
	}
	legacy, err := os.ReadFile(oldPath)
	if err != nil {
		t.Fatalf("reading legacy config: %v", err)
	}
	if string(legacy) != "old" {
		t.Fatalf("legacy config changed = %q, want %q", legacy, "old")
	}
	data, err := os.ReadFile(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new" {
		t.Fatalf("destination was overwritten: %q", data)
	}
}
