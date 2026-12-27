package main

import (
	"bytes"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestLoggerPreservesSecretsInConsoleAndDebugLog(t *testing.T) {
	stdout, debug := captureLogs(t, func() {
		args.Password = "test-pass & value"
		args.Nzblnk = "nzblnk://?h=test-header&p=" + url.QueryEscape(args.Password)
		for _, output := range []func(string, ...interface{}){Log.Info, Log.Warn, Log.Error, Log.Succ, Log.Debug} {
			output("URL %s; password %s; encoded %s; path %s; 100%% complete", args.Nzblnk, args.Password,
				url.QueryEscape(args.Password), "Example{{older-test-password}}.nzb")
		}
	})
	for name, output := range map[string]string{"console": stdout, "debug log": debug} {
		for _, secret := range []string{"nzblnk://", "test-pass & value", url.QueryEscape("test-pass & value"), "older-test-password"} {
			if !strings.Contains(output, secret) {
				t.Errorf("%s did not preserve %q", name, secret)
			}
		}
		if strings.Contains(output, "[redacted]") || !strings.Contains(output, "100% complete") {
			t.Errorf("%s altered the message or lost safe diagnostics", name)
		}
	}
}

func TestLoggerWithDebugDisabled(t *testing.T) {
	stdout, debug := captureLogs(t, func() {
		args.Debug = false
		Log.Info("visible message")
		Log.Debug("hidden message")
	})
	if !strings.Contains(stdout, "visible message") || strings.Contains(stdout, "hidden message") {
		t.Errorf("console output = %q", stdout)
	}
	if debug != "" {
		t.Errorf("debug output = %q, want empty", debug)
	}
}

func TestInitLoggerWritesToConfiguredPath(t *testing.T) {
	originalLogger, originalLoggerFile := logger, loggerFile
	t.Cleanup(func() { logger, loggerFile = originalLogger, originalLoggerFile })
	path := filepath.Join(t.TempDir(), "debug.log")
	initLogger(path)
	logger.Print("test log entry")
	logClose()

	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "test log entry") {
		t.Fatalf("log contents = %q, error = %v", data, err)
	}
}

func captureLogs(t *testing.T, write func()) (string, string) {
	t.Helper()
	originalArgs := args
	originalStdout := os.Stdout
	originalLogFile := logFile
	originalLogger := logger
	originalLoggerFile := loggerFile
	console, err := os.CreateTemp(t.TempDir(), "console")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		args = originalArgs
		os.Stdout = originalStdout
		logFile = originalLogFile
		logger = originalLogger
		loggerFile = originalLoggerFile
		console.Close()
	}()
	var debug bytes.Buffer
	args.Debug = true
	os.Stdout = console
	loggerFile = console // Prevent initLogger from opening the user's real log.
	logger = log.New(&debug, "", 0)

	write()
	if _, err := console.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	if _, err := stdout.ReadFrom(console); err != nil {
		t.Fatal(err)
	}
	return stdout.String(), debug.String()
}

// closing the log concurrent with the first lazy initialization must not
// race - before the fix both the variable publication and the double open
// raced in this scenario
func TestLoggerConcurrentInitAndClose(t *testing.T) {
	originalArgs, originalLogger, originalLoggerFile, originalLogFile, originalClosed := args, logger, loggerFile, logFile, logClosed
	t.Cleanup(func() {
		loggerMu.Lock()
		args = originalArgs
		logger = originalLogger
		loggerFile = originalLoggerFile
		logFile = originalLogFile
		logClosed = originalClosed
		loggerMu.Unlock()
	})

	args.Debug = true
	loggerMu.Lock()
	loggerFile = nil
	logClosed = false
	loggerMu.Unlock()
	logFile = filepath.Join(t.TempDir(), "race.log")

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			Log.Info("concurrent message")
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		logClose()
	}()
	wg.Wait()
}

// initLogger must return its error instead of exiting: it runs while
// ensureLogger holds loggerMu and exit() takes loggerMu again via logClose,
// so exiting inside initLogger deadlocked the program (regression test)
func TestInitLoggerReturnsError(t *testing.T) {
	// a log path whose directory component is a file cannot be created
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := initLogger(filepath.Join(blocker, "nzb-monkey-go.log")); err == nil {
		t.Error("expected an error for an uncreatable log path")
	}
}
