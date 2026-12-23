package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrateConfigFileCopiesLegacyFile(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old-config.txt")
	newPath := filepath.Join(dir, "new-directory", "new-config.txt")
	want := []byte("old")
	if err := os.WriteFile(oldPath, want, 0600); err != nil {
		t.Fatal(err)
	}

	migrateConfigFile(oldPath, newPath)
	got, err := os.ReadFile(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("migrated config = %q, want %q", got, want)
	}
	if _, err := os.Stat(oldPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("legacy config still exists or cannot be checked: %v", err)
	}
}

func TestMigrateConfigFilePreservesLegacyFileWhenCopyFails(t *testing.T) {
	if oldPath := os.Getenv("NZB_MONKEY_TEST_MIGRATION_OLD_PATH"); oldPath != "" {
		conf.General.Error_wait_time = -1
		migrateConfigFile(oldPath, filepath.Join(filepath.Dir(oldPath), "not-a-directory", "new-config.txt"))
		return
	}

	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old-config.txt")
	if err := os.WriteFile(oldPath, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "not-a-directory"), []byte("block"), 0600); err != nil {
		t.Fatal(err)
	}

	command := exec.Command(os.Args[0], "-test.run=^TestMigrateConfigFilePreservesLegacyFileWhenCopyFails$")
	command.Env = append(os.Environ(), "NZB_MONKEY_TEST_MIGRATION_OLD_PATH="+oldPath)
	output, err := command.CombinedOutput()
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 1 {
		t.Fatalf("migration exit error = %v, output = %s; want exit code 1", err, output)
	}
	if !strings.Contains(string(output), "Error migrating config file") {
		t.Fatalf("migration output = %s; want migration error", output)
	}
	if data, err := os.ReadFile(oldPath); err != nil || string(data) != "old" {
		t.Errorf("legacy config = %q, error = %v", data, err)
	}
}

func TestMigrateConfigFilePreservesLegacyFileWhenDestinationExists(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old-config.txt")
	newPath := filepath.Join(dir, "new-config.txt")
	if err := os.WriteFile(oldPath, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}

	migrateConfigFile(oldPath, newPath)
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
