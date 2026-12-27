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

func checkCategories(target string, defaultConfig string) string {
	// If a category argument is provided, it takes precedence
	if args.Category != "" {
		return args.Category
	}

	// Determine category based on configuration
	switch conf.General.Categorize {
	case "default":
		return defaultConfig
	case "off":
		return ""
	case "auto":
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
	case "manual":
		if targets[target].getCategories == nil {
			return ""
		}
		fmt.Println()
		Log.Info("Manual category selection")
		Log.Info("Getting categories from %s ...", targets[target].name)
		if categories, err := targets[target].getCategories(); err == nil {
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
				Log.Warn("%s returned no categories", targets[target].name)
			}
		} else {
			Log.Error("Unable to get categories: %s", err.Error())
		}
	default:
		Log.Warn("Invalid categorization mode '%s'", conf.General.Categorize)
	}
	return ""
}

func inputReader() string {
	reader := bufio.NewReader(os.Stdin)
	input, err := reader.ReadString('\n')
	if err != nil {
		if errors.Is(err, io.EOF) { // prefered way by GoLang doc
			os.Exit(0)
		}
		Log.Warn("An error occurred while reading input. Please try again")
		return ""
	}
	return strings.TrimSpace(input)
}
