package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Tensai75/nzbparser"
)

// search engine structure
type SearchEngine struct {
	name         string
	signinPage   string
	signinURL    string
	searchURL    string
	dateQuery    func(date time.Time) string
	maxRetention int
	downloadURL  string
	regexString  string
	jsonPath     string
	groupNo      int
	search       func(engine SearchEngine, name string) error
	stringRegx   []RegexPattern
}

type RegexPattern struct {
	pattern     string
	replacement string
}

// search engines map
type SearchEngines map[string]SearchEngine

// global searchEngines map
var searchEngines = SearchEngines{
	"nzbindex": SearchEngine{
		name:      "NZBIndex",
		searchURL: "https://nzbindex.com/api/search?q=%s",
		dateQuery: func(date time.Time) string {
			days := int(time.Since(date).Hours() / 24)
			return fmt.Sprintf("&minage=%d&maxage=%d", days-max(0, conf.Indexer.DateRange), days+max(1, conf.Indexer.DateRange))
		},
		maxRetention: 400,
		downloadURL:  "https://nzbindex.com/api/download/%s.nzb",
		jsonPath:     "data.content.0.id",
		search:       jsonSearch,
	},
	"nzbking": SearchEngine{
		name:       "NZBKing",
		signinPage: "https://nzbking.com/signin.html",
		signinURL:  "https://nzbking.com/signin/",
		searchURL:  "https://nzbking.com/?q=%s",
		dateQuery: func(date time.Time) string {
			return fmt.Sprintf("&from=%s&to=%s", date.AddDate(0, 0, -max(0, conf.Indexer.DateRange)).Format("2006-01-02"), date.AddDate(0, 0, max(1, conf.Indexer.DateRange)).Format("2006-01-02"))
		},
		downloadURL: "https://nzbking.com/nzb:%s/",
		regexString: `href="\/nzb:(.+?)\/"`,
		groupNo:     1,
		search:      nzbkingSearch,
		stringRegx: []RegexPattern{
			{
				pattern:     `((\.| |_)-(\.| |_)|\.|_)+`,
				replacement: " ",
			},
			{
				pattern:     `~+`,
				replacement: "",
			},
		},
	},
	"binsearch": SearchEngine{
		name:         "Binsearch",
		searchURL:    "https://binsearch.info/search?q=%s",
		maxRetention: 400,
		downloadURL:  "https://binsearch.info/nzb?%s=on",
		regexString:  `href="\/details\/([^"]+)"`,
		groupNo:      1,
		search:       htmlSearch,
	},
	"easynews": SearchEngine{
		name: "Easynews Search",
		// https://members.easynews.com/2.0/search/solr-search/?fly=2&sbj=TEST&pby=1000&pno=1&d1=11.12.2025&d2=12.12.2025
		// the search URL does not contain a placeholder for the search string because it is added later depending on the search type (subject or keyword search)
		searchURL:   "https://members.easynews.com/2.0/search/solr-search/?fly=2&pby=1000&pno=1&sS=0&st=adv&safeO=0&sb=1",
		downloadURL: "https://members.easynews.com/2.0/api/dl-nzb",
		dateQuery: func(date time.Time) string {
			return fmt.Sprintf("&d1=%s&d2=%s", date.AddDate(0, 0, -max(0, conf.Indexer.DateRange)).Format("02.01.2006"), date.AddDate(0, 0, max(1, conf.Indexer.DateRange)).Format("02.01.2006"))
		},
		search: easynewsSearch,
		stringRegx: []RegexPattern{
			{
				pattern:     `~+`,
				replacement: "",
			},
		},
	},
	"directsearch": SearchEngine{
		name:   "NZB direct search",
		search: nzbdirectsearch,
	},
}

func (s *SearchEngine) cleanSearchString(searchString string) string {
	result := searchString
	for _, regexPattern := range s.stringRegx {
		r, err := regexp.Compile(regexPattern.pattern)
		if err != nil {
			continue
		}
		result = r.ReplaceAllString(result, regexPattern.replacement)
	}
	return result
}

func (s SearchEngine) getSearchURL(searchString string) string {
	result := fmt.Sprintf(s.searchURL, url.QueryEscape(searchString))
	if conf.Indexer.UseDate && s.dateQuery != nil {
		result += s.dateQuery(args.Time)
	}
	logInfo("Search URL: %s", result)
	return result
}

func (s SearchEngine) checkRetention() error {
	if conf.Indexer.UseDate && s.maxRetention > 0 && args.Time.Before(time.Now().AddDate(0, 0, -s.maxRetention)) {
		return fmt.Errorf("search date is beyond the maximum retention period")
	}
	return nil
}

// default search function for html response
func htmlSearch(engine SearchEngine, name string) error {
	var err error
	var body string
	var searchRegexp *regexp.Regexp
	var match []string
	if err = engine.checkRetention(); err != nil {
		return err
	}
	searchString := engine.cleanSearchString(args.Header)
	body, _, err = loadURL(engine.getSearchURL(searchString))
	if err != nil {
		return fmt.Errorf("error calling search URL: %s", err.Error())
	}
	searchRegexp, err = regexp.Compile(engine.regexString)
	if err != nil {
		return fmt.Errorf("error compiling regex: %s", err.Error())
	}
	match = searchRegexp.FindStringSubmatch(body)
	if match == nil {
		return fmt.Errorf("no results found")
	}
	if len(match) < engine.groupNo+1 {
		return fmt.Errorf("invalid regex group number")
	}
	body, _, err = loadURL(fmt.Sprintf(engine.downloadURL, match[engine.groupNo]))
	if err != nil {
		return fmt.Errorf("error calling download URL: %s", err.Error())
	}
	nzb, err := nzbparser.ParseString(body)
	if err != nil {
		return fmt.Errorf("error parsing NZB file: %s", err.Error())
	}
	if nzb.Files.Len() == 0 {
		return fmt.Errorf("the returned NZB file is empty")
	}
	processResult(nzb, name)
	return nil
}

// default search function for json response
func jsonSearch(engine SearchEngine, name string) error {
	var err error
	var body string
	var result interface{}
	var value string
	if err = engine.checkRetention(); err != nil {
		return err
	}
	searchString := engine.cleanSearchString(args.Header)
	body, _, err = loadURL(engine.getSearchURL(searchString))
	if err != nil {
		return fmt.Errorf("error calling search URL: %s", err.Error())
	}
	err = json.Unmarshal([]byte(body), &result)
	if err != nil {
		Log.Debug("JSON parse error: %s", err.Error())
		Log.Debug("Response body: %s", body)
		return fmt.Errorf("not a valid JSON response")
	}
	for key := range strings.SplitSeq(engine.jsonPath, ".") {
		switch node := result.(type) {
		case map[string]any:
			next, ok := node[key]
			if !ok || next == nil {
				return fmt.Errorf("no results found")
			}
			result = next
		case []any:
			number, err := strconv.Atoi(key)
			if err != nil || number < 0 || number >= len(node) || node[number] == nil {
				return fmt.Errorf("no results found")
			}
			result = node[number]
		default:
			return fmt.Errorf("no results found")
		}
	}
	switch v := result.(type) {
	case float64:
		value = fmt.Sprintf("%d", int64(v))
	case string:
		value = v
	default:
		return fmt.Errorf("no results found")
	}
	body, _, err = loadURL(fmt.Sprintf(engine.downloadURL, value))
	if err != nil {
		return fmt.Errorf("error calling download URL: %s", err.Error())
	}
	nzb, err := nzbparser.ParseString(body)
	if err != nil {
		return fmt.Errorf("error parsing NZB file: %s", err.Error())
	}
	if nzb.Files.Len() == 0 {
		return fmt.Errorf("the returned NZB file is empty")
	}
	processResult(nzb, name)
	return nil
}
