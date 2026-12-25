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

func checkCategories() map[string]string {

	// selected categories per target - targets may use different category
	// names, so manual selection is repeated for every target that
	// supports categories
	selected := make(map[string]string)

	if conf.General.Categorize == "auto" {
		fmt.Println()
		Log.Info("Automatic checking for categories ...")
		for _, category := range conf.Categories {
			if categoryRegexp, err := regexp.Compile("(?i)" + category.regex); err == nil {
				if categoryRegexp.Match([]byte(args.Title)) {
					Log.Info("Using category '%s'", category.name)
					for _, target := range conf.General.Targets {
						selected[target] = category.name
					}
					return selected
				}
			} else {
				Log.Warn("Error in the Regexp for '%s'", category.name)
			}
		}
		Log.Warn("No category did match")
		return selected
	}

	if conf.General.Categorize == "manual" {
		asked := make(map[string]bool)
		for _, targetName := range conf.General.Targets {
			target, ok := targets[targetName]
			if !ok || target.getCategories == nil || asked[targetName] {
				continue
			}
			asked[targetName] = true

			fmt.Println()
			Log.Info("Manual category selection")
			Log.Info("Getting categories from %s ...", target.name)
			categories, err := target.getCategories()
			if err != nil {
				Log.Error("Unable to get categories: %s", err.Error())
				continue
			}
			if len(categories) == 0 {
				Log.Warn("%s returned no categories", target.name)
				continue
			}
			fmt.Printf("   Please select category for %s:\n", target.name)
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
					break
				}
				input, err = strconv.Atoi(str)
				if err != nil {
					Log.Error("Not a number: %s", str)
					continue
				}
				if input > 0 && input <= len(categories) {
					Log.Info("Using category '%s'", categories[input-1])
					selected[targetName] = categories[input-1]
				} else {
					input = 0
				}
			}
		}
	}
	return selected
}

func inputReader() string {
	reader := bufio.NewReader(os.Stdin)
	input, err := reader.ReadString('\n')
	if err != nil {
		if errors.Is(err, io.EOF) { // prefered way by GoLang doc
			os.Exit(0)
		}
		Log.Warn("An error occurred while reading input. Please try again", err)
		return ""
	}
	return strings.TrimSpace(input)
}
