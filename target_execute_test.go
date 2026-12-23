package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestExecutePushLogsPasswordFilenames(t *testing.T) {
	for _, failWrite := range []bool{false, true} {
		name := "saved file"
		if failWrite {
			name = "write error"
		}
		t.Run(name, func(t *testing.T) {
			originalExecute := conf.Execute
			t.Cleanup(func() { conf.Execute = originalExecute })
			dir := t.TempDir()
			conf.Execute = Execute{
				Nzbsavepath: dir, Passtofile: true, Dontexecute: true,
				CleanUpEnable: true, CleanUpMaxAge: 1,
			}
			oldFile := filepath.Join(dir, "Older{{older-test-password}}.nzb")
			if err := os.WriteFile(oldFile, []byte("old NZB"), 0600); err != nil {
				t.Fatal(err)
			}
			oldTime := time.Now().Add(-48 * time.Hour)
			if err := os.Chtimes(oldFile, oldTime, oldTime); err != nil {
				t.Fatal(err)
			}
			newFile := filepath.Join(dir, "Example{{current-test-password}}.nzb")
			if failWrite {
				if err := os.Mkdir(newFile, 0700); err != nil {
					t.Fatal(err)
				}
			}
			stdout, debug := captureLogs(t, func() {
				args.Title = "Example"
				args.Password = "current-test-password"
				err := execute_push("test NZB", "")
				if (err != nil) != failWrite {
					t.Fatalf("execute_push() error = %v, want failure: %v", err, failWrite)
				}
				if err != nil {
					Log.Error("%s", err)
				}
			})
			for _, output := range []string{stdout, debug} {
				if !strings.Contains(output, "older-test-password") {
					t.Error("cleanup diagnostics did not include the password-bearing filename")
				}
				if failWrite && !strings.Contains(output, "current-test-password") {
					t.Error("write error did not include the password-bearing filename")
				}
			}
			if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
				t.Fatalf("old NZB was not cleaned up: %v", err)
			}
			if !failWrite {
				if data, err := os.ReadFile(newFile); err != nil || string(data) != "test NZB" {
					t.Fatalf("saved NZB changed: data = %q, error = %v", data, err)
				}
			}
		})
	}
}
