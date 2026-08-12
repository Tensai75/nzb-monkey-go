package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureDirectoryCreatesMissingPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "nzb")

	if err := ensureDirectory(path); err != nil {
		t.Fatalf("ensureDirectory() error = %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("created path stat error = %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("created path is not a directory")
	}
}

func TestEnsureDirectoryAcceptsExistingDirectory(t *testing.T) {
	path := t.TempDir()
	if err := ensureDirectory(path); err != nil {
		t.Fatalf("ensureDirectory() error = %v", err)
	}
}

func TestEnsureDirectoryRejectsExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nzb")
	if err := os.WriteFile(path, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}

	err := ensureDirectory(path)
	if err == nil || !strings.Contains(err.Error(), "is not a directory") {
		t.Fatalf("ensureDirectory() error = %v, want not-a-directory error", err)
	}
}
