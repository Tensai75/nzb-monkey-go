package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/fatih/color"
)

type Categories []string

func checkCategories() string {

	if conf.General.Categorize == "auto" {
		fmt.Println()
		Log.Info("Automatic checking for categories ...")
		for _, category := range conf.Categories {
			if categoryRegexp, err := regexp.Compile("(?i)" + category.regex); err == nil {
				if categoryRegexp.Match([]byte(args.Title)) {
					Log.Info("Using category '%s'", category.name)
					return category.name
				}
			} else {
				Log.Warn("Error in the Regexp for '%s'", category.name)
			}
		}
		Log.Warn("No category did match")
		return ""
	}

	// find the first configured target that supports category retrieval
	var catTarget Target
	catTargetFound := false
	for _, targetName := range conf.General.Targets {
		if target, ok := targets[targetName]; ok && target.getCategories != nil {
			catTarget = target
			catTargetFound = true
			break
		}
	}

	if conf.General.Categorize == "manual" && catTargetFound {
		fmt.Println()
		Log.Info("Manual category selection")
		Log.Info("Getting categories from %s ...", catTarget.name)
		if categories, err := catTarget.getCategories(); err == nil {
			if len(categories) > 0 {
				fmt.Printf("   Please select category:\n")
				color.Set(color.FgCyan)
				for i, category := range categories {
					fmt.Printf("             %d - %s\n", i+1, category)
				}
				fmt.Printf("             X - no category\n")
				color.Unset()
				input := 0
				for input == 0 {
					fmt.Print("   Enter the number of the category: ")
					str := inputReader()
					if str == "x" || str == "X" {
						Log.Info("No category was selected")
						return ""
					}
					input, err = strconv.Atoi(str)
					if err != nil {
						Log.Error("Not a number: %s", str)
						continue
					}
					if input > 0 && input <= len(categories) {
						Log.Info("Using category '%s'", categories[input-1])
						return categories[input-1]
					} else {
						input = 0
					}
				}
			} else {
				Log.Warn("%s returned no categories", catTarget.name)
			}
		} else {
			Log.Error("Unable to get categories: %s", err.Error())
		}
	}
	return ""
}

// shared stdin reader - a new bufio.Reader per call would discard
// input already buffered by the previous reader
var stdinReader = bufio.NewReader(os.Stdin)

func inputReader() string {
	input, err := stdinReader.ReadString('\n')
	if err != nil {
		if errors.Is(err, io.EOF) { // prefered way by GoLang doc
			os.Exit(0)
		}
		Log.Warn("An error occurred while reading input. Please try again: %s", err)
		return ""
	}
	return strings.TrimSpace(input)
}
