package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	originalConf, originalConfFile, originalArgs, originalLog := conf, confFile, args, Log
	t.Cleanup(func() { conf, confFile, args, Log = originalConf, originalConfFile, originalArgs, originalLog })
	Log.Warn = func(string, ...interface{}) {}

	cases := []struct {
		name           string
		config         string
		debugArg       bool
		wantDebug      bool
		wantTargets    []string
		wantEngines    []string
		wantCategories []CategorySettings
	}{
		{
			name: "defaults and config debug",
			config: "[GENERAL]\ntarget = EXECUTE, SABNZBD, UNKNOWN\ndebug = true\n" +
				"[CATEGORIZER]\nMovies = movie.*\n" +
				"[SEARCHENGINES]\nnzbking = 3\nnzbindex = 1\nbinsearch = 0\nunknown = 2\n",
			wantDebug:      true,
			wantTargets:    []string{"EXECUTE", "SABNZBD"},
			wantEngines:    []string{"nzbindex", "nzbking"},
			wantCategories: []CategorySettings{{name: "Movies", regex: "movie.*"}},
		},
		{
			name:        "argument debug takes precedence",
			config:      "[GENERAL]\ntarget = NZBGET\ndebug = false\n[SEARCHENGINES]\nbinsearch = 1\n",
			debugArg:    true,
			wantDebug:   true,
			wantTargets: []string{"NZBGET"},
			wantEngines: []string{"binsearch"},
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			confFile = filepath.Join(t.TempDir(), "config.txt")
			if err := os.WriteFile(confFile, []byte(test.config), 0600); err != nil {
				t.Fatal(err)
			}
			args.Debug = test.debugArg
			loadConfig()

			if !reflect.DeepEqual(conf.General.Targets, test.wantTargets) {
				t.Errorf("targets = %v, want %v", conf.General.Targets, test.wantTargets)
			}
			if !reflect.DeepEqual(conf.Searchengines, test.wantEngines) {
				t.Errorf("search engines = %v, want %v", conf.Searchengines, test.wantEngines)
			}
			if !reflect.DeepEqual(conf.Categories, test.wantCategories) {
				t.Errorf("categories = %v, want %v", conf.Categories, test.wantCategories)
			}
			if args.Debug != test.wantDebug {
				t.Errorf("debug = %v, want %v", args.Debug, test.wantDebug)
			}
			if conf.Directsearch.Connections != 20 || !conf.Directsearch.OneInstanceOnly {
				t.Errorf("direct search defaults = %+v", conf.Directsearch)
			}
		})
	}
}
