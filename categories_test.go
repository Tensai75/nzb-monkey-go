package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestCheckCategoriesArgumentPrecedence(t *testing.T) {
	oldArgs, oldMode, oldCategories := args, conf.General.Categorize, conf.Categories
	t.Cleanup(func() {
		args, conf.General.Categorize, conf.Categories = oldArgs, oldMode, oldCategories
		delete(targets, "TEST_CATEGORY")
	})

	targets["TEST_CATEGORY"] = Target{
		getCategories: func() (Categories, error) {
			t.Error("category lookup should not run when an argument is provided")
			return nil, nil
		},
	}
	args.Category = "requested"
	args.Title = "matching title"
	conf.Categories = []CategorySettings{{name: "automatic", regex: "matching"}}
	for _, mode := range []string{"off", "default", "auto", "manual", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			conf.General.Categorize = mode
			if got := checkCategories("TEST_CATEGORY", ""); got != "requested" {
				t.Errorf("category = %q, want %q", got, "requested")
			}
		})
	}
}

func TestCheckCategoriesModes(t *testing.T) {
	oldArgs, oldMode, oldCategories, oldWarn := args, conf.General.Categorize, conf.Categories, Log.Warn
	t.Cleanup(func() {
		args, conf.General.Categorize, conf.Categories, Log.Warn = oldArgs, oldMode, oldCategories, oldWarn
	})
	args.Category = ""
	args.Title = "matching title"
	conf.Categories = []CategorySettings{{name: "automatic", regex: "matching"}}
	for _, test := range []struct {
		mode, defaultCategory, want, warning string
	}{
		{mode: "off", defaultCategory: "fallback"},
		{mode: "default", defaultCategory: "fallback", want: "fallback"},
		{mode: "default"},
		{mode: "auto", defaultCategory: "fallback", want: "automatic"},
		{mode: "manual", defaultCategory: "fallback"},
		{mode: "invalid", defaultCategory: "fallback", warning: "invalid"},
	} {
		t.Run(test.mode+"/"+test.defaultCategory, func(t *testing.T) {
			var warnings []string
			Log.Warn = func(format string, values ...interface{}) {
				warnings = append(warnings, fmt.Sprintf(format, values...))
			}
			conf.General.Categorize = test.mode
			if got := checkCategories("EXECUTE", test.defaultCategory); got != test.want {
				t.Errorf("category = %q, want %q", got, test.want)
			}
			if test.warning == "" && len(warnings) != 0 {
				t.Errorf("unexpected warnings: %v", warnings)
			} else if test.warning != "" && (len(warnings) != 1 || !strings.Contains(warnings[0], test.warning)) {
				t.Errorf("warnings = %v, want warning containing %q", warnings, test.warning)
			}
		})
	}
}
