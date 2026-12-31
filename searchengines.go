package main

import (
	"encoding/json"
	"fmt"
	stdhtml "html"
	"io"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Tensai75/nzbparser"
	"golang.org/x/net/html"
)

// search engine structure
type SearchEngine struct {
	name            string
	signinPage      string
	signinURL       string
	searchURL       string
	dateQuery       func(date time.Time) string
	maxRetention    int
	downloadURL     string
	regexString     string // Regular expression string for extracting search results
	groupNoId       int    // Group number for the ID in the regex match
	groupNoSubject  int    // Group number for the subject in the regex match
	groupNoDate     int    // Group number for the date in the regex match
	jsonPathResults string // JSON path to the search results array in the API response
	jsonPathId      string // JSON path to the ID field in the search result
	jsonPathSubject string // JSON path to the subject field in the search result
	jsonPathDate    string // JSON path to the date field in the search result
	dateFormat      string // Date format used by the search engine
	search          func(engine SearchEngine, name string) error
	stringRegx      []RegexPattern
}

type RegexPattern struct {
	pattern     string
	replacement string
}

type searchCandidate struct {
	id      string
	date    time.Time
	subject string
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
		maxRetention:    400,
		downloadURL:     "https://nzbindex.com/api/download/%s.nzb",
		jsonPathResults: "data.content.0",
		jsonPathId:      "id",
		jsonPathSubject: "name",
		jsonPathDate:    "posted",
		dateFormat:      "unix timestamp",
		search:          jsonSearch,
	},
	"nzbking": SearchEngine{
		name:       "NZBKing",
		signinPage: "https://nzbking.com/signin.html",
		signinURL:  "https://nzbking.com/signin/",
		searchURL:  "https://nzbking.com/?q=%s",
		dateQuery: func(date time.Time) string {
			return fmt.Sprintf("&from=%s&to=%s", date.AddDate(0, 0, -max(0, conf.Indexer.DateRange)).Format("2006-01-02"), date.AddDate(0, 0, max(1, conf.Indexer.DateRange)).Format("2006-01-02"))
		},
		downloadURL:    "https://nzbking.com/nzb:%s/",
		regexString:    `<div class='search-subject'>\s*?(.*?)\s*?<br>[\s\S]*?<a href="\/nzb:(.+?)\/"[\s\S]*?<div class='search-age'>\s*?(\d+)`,
		groupNoId:      2,
		groupNoSubject: 1,
		groupNoDate:    3,
		dateFormat:     "relativeDay",
		search:         nzbkingSearch,
		stringRegx: []RegexPattern{
			{
				pattern:     `((\.| |_)-(\.| |_)|\.|_)+`,
				replacement: " ",
			},
			{
				pattern:     `[~<>]+`,
				replacement: "",
			},
		},
	},
	"binsearch": SearchEngine{
		name:           "Binsearch",
		searchURL:      "https://binsearch.info/search?q=%s",
		maxRetention:   400,
		downloadURL:    "https://binsearch.info/nzb?%s=on",
		regexString:    `href="\/details\/([^"]+)">([^<]*)<[\s\S]*?>(\d+ (?:hours?|days?))`,
		groupNoId:      1,
		groupNoSubject: 2,
		groupNoDate:    3,
		dateFormat:     "relativeDayHour",
		search:         htmlSearch,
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
	if conf.Indexer.UseDate && !args.Time.IsZero() && s.dateQuery != nil {
		result += s.dateQuery(args.Time)
	}
	return result
}

func (s SearchEngine) checkRetention() error {
	if conf.Indexer.UseDate && s.maxRetention > 0 && !args.Time.IsZero() && args.Time.Before(time.Now().AddDate(0, 0, -s.maxRetention)) {
		return fmt.Errorf("search date is beyond the maximum retention period")
	}
	return nil
}

// default search function for html response
func htmlSearch(engine SearchEngine, name string) error {
	var err error
	var body string
	if err = engine.checkRetention(); err != nil {
		return err
	}
	searchString := engine.cleanSearchString(args.Header)
	body, _, err = loadURL(engine.getSearchURL(searchString))
	if err != nil {
		return fmt.Errorf("error calling search URL: %s", err.Error())
	}
	candidates, err := engine.htmlSearchCandidates(body)
	if err != nil {
		return err
	}
	selected, err := selectSearchCandidate(candidates, inputReader, os.Stdout)
	if err != nil || selected < 0 {
		return err
	}
	body, _, err = loadURL(fmt.Sprintf(engine.downloadURL, candidates[selected].id))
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
	candidates := engine.jsonSearchCandidates(result)
	selected, err := selectSearchCandidate(candidates, inputReader, os.Stdout)
	if err != nil || selected < 0 {
		return err
	}
	body, _, err = loadURL(fmt.Sprintf(engine.downloadURL, candidates[selected].id))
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

func (engine SearchEngine) htmlSearchCandidates(body string) ([]searchCandidate, error) {
	expression, err := regexp.Compile(engine.regexString)
	if err != nil {
		return nil, fmt.Errorf("error compiling regex: %w", err)
	}
	if engine.groupNoId < 0 || engine.groupNoId > expression.NumSubexp() || engine.groupNoSubject < 0 || engine.groupNoSubject > expression.NumSubexp() || engine.groupNoDate < 0 || engine.groupNoDate > expression.NumSubexp() {
		return nil, fmt.Errorf("invalid regex group number")
	}
	if engine.groupNoSubject > 0 || engine.groupNoDate > 0 {
		var candidates []searchCandidate
		now := time.Now()
		for _, match := range expression.FindAllStringSubmatch(body, -1) {
			candidate := searchCandidate{id: stdhtml.UnescapeString(match[engine.groupNoId])}
			if candidate.id == "" {
				continue
			}
			if engine.groupNoSubject > 0 {
				candidate.subject = strings.TrimSpace(stdhtml.UnescapeString(match[engine.groupNoSubject]))
			}
			if candidate.subject == "" {
				candidate.subject = candidate.id
			}
			if engine.groupNoDate > 0 {
				value := strings.TrimSpace(stdhtml.UnescapeString(match[engine.groupNoDate]))
				switch engine.dateFormat {
				case "relativeDay":
					if days, err := strconv.Atoi(value); err == nil && days >= 0 {
						candidate.date = now.AddDate(0, 0, -days)
					}
				case "relativeDayHour":
					fields := strings.Fields(value)
					if len(fields) == 2 {
						if amount, err := strconv.Atoi(fields[0]); err == nil && amount >= 0 {
							switch fields[1] {
							case "day", "days":
								candidate.date = now.AddDate(0, 0, -amount)
							case "hour", "hours":
								if duration, err := time.ParseDuration(fields[0] + "h"); err == nil {
									candidate.date = now.Add(-duration)
								}
							}
						}
					}
				case "unix timestamp":
					if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
						candidate.date = time.Unix(seconds, 0)
					}
				case "":
					if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
						candidate.date = time.Unix(seconds, 0)
					} else if date, err := time.Parse(time.RFC3339, value); err == nil {
						candidate.date = date
					} else if date, err := time.Parse(time.DateOnly, value); err == nil {
						candidate.date = date
					}
				default:
					if date, err := time.Parse(engine.dateFormat, value); err == nil {
						candidate.date = date
					}
				}
			}
			candidates = append(candidates, candidate)
		}
		return candidates, nil
	}
	tokenizer := html.NewTokenizer(strings.NewReader(body))
	var candidates []searchCandidate
	var candidate *searchCandidate
	var subject strings.Builder
	var resultSubject strings.Builder
	subjectDepth := 0
	collectSubject := false
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			if err := tokenizer.Err(); err != io.EOF {
				return nil, err
			}
			return candidates, nil
		case html.StartTagToken:
			token := tokenizer.Token()
			if token.Data == "div" {
				if subjectDepth > 0 {
					subjectDepth++
				} else {
					for _, attribute := range token.Attr {
						if attribute.Key == "class" && strings.Contains(" "+attribute.Val+" ", " search-subject ") {
							subjectDepth = 1
							collectSubject = true
							resultSubject.Reset()
						}
					}
				}
			} else if token.Data == "br" && subjectDepth > 0 {
				collectSubject = false
			}
			if token.Data == "a" {
				match := expression.FindStringSubmatch(token.String())
				if match != nil {
					candidate = &searchCandidate{id: match[engine.groupNoId]}
					if subjectDepth > 0 {
						candidate.subject = strings.Join(strings.Fields(resultSubject.String()), " ")
					}
					subject.Reset()
				}
			}
		case html.TextToken:
			text := tokenizer.Text()
			if collectSubject {
				resultSubject.Write(text)
			}
			if candidate != nil {
				subject.Write(text)
			}
		case html.EndTagToken:
			token := tokenizer.Token()
			if token.Data == "div" && subjectDepth > 0 {
				subjectDepth--
				if subjectDepth == 0 {
					collectSubject = false
				}
			}
			if token.Data == "a" && candidate != nil {
				if candidate.subject == "" {
					candidate.subject = strings.TrimSpace(subject.String())
				}
				if candidate.subject == "" {
					candidate.subject = candidate.id
				}
				candidates = append(candidates, *candidate)
				candidate = nil
			}
		}
	}
}

func (engine SearchEngine) jsonSearchCandidates(result any) []searchCandidate {
	var candidates []searchCandidate
	fieldValue := func(node any, path string) any {
		if path == "" {
			return nil
		}
		for _, key := range strings.Split(path, ".") {
			switch value := node.(type) {
			case map[string]any:
				node = value[key]
			case []any:
				index, err := strconv.Atoi(key)
				if err != nil || index < 0 || index >= len(value) {
					return nil
				}
				node = value[index]
			default:
				return nil
			}
		}
		return node
	}
	var visit func(any, []string)
	visit = func(node any, keys []string) {
		if len(keys) == 0 {
			if items, ok := node.([]any); ok {
				for _, item := range items {
					visit(item, nil)
				}
				return
			}
			var id string
			switch value := fieldValue(node, engine.jsonPathId).(type) {
			case string:
				id = value
			case float64:
				id = strconv.FormatInt(int64(value), 10)
			}
			if id == "" {
				return
			}
			subject, _ := fieldValue(node, engine.jsonPathSubject).(string)
			if subject == "" {
				subject = id
			}
			var date time.Time
			switch value := fieldValue(node, engine.jsonPathDate).(type) {
			case float64:
				date = time.Unix(int64(value), 0)
			case string:
				if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
					date = time.Unix(seconds, 0)
				} else if parsed, err := time.Parse(time.RFC3339, value); err == nil {
					date = parsed
				}
			}
			candidates = append(candidates, searchCandidate{id: id, subject: subject, date: date})
			return
		}
		switch value := node.(type) {
		case map[string]any:
			visit(value[keys[0]], keys[1:])
		case []any:
			if _, err := strconv.Atoi(keys[0]); err == nil {
				for _, item := range value {
					visit(item, keys[1:])
				}
			}
		}
	}
	if engine.jsonPathResults != "" {
		visit(result, strings.Split(engine.jsonPathResults, "."))
	}
	return candidates
}

func selectSearchCandidate(candidates []searchCandidate, readInput func() string, output io.Writer) (int, error) {
	if len(candidates) == 0 {
		return -1, fmt.Errorf("no results found")
	}
	if len(candidates) > 10 {
		candidates = candidates[:10]
	}
	if !conf.Indexer.PromptForMultipleResults || len(candidates) == 1 {
		return 0, nil
	}
	fmt.Println()
	Log.Warn("Multiple search results found")
	fmt.Println()
	space := " "
	for index, candidate := range candidates {
		if index == 9 {
			space = ""
		}
		fmt.Fprintf(output, green("   %d. %s [%s]  %s\n"), index+1, space, candidate.date.Format("2006-01-02"), candidate.subject)
	}
	fmt.Println()
	for {
		fmt.Fprint(output, yellow("   Select a result number, or X to ignore all: "))
		choice := readInput()
		if strings.EqualFold(choice, "x") {
			return -1, nil
		}
		number, err := strconv.Atoi(choice)
		if err == nil && number > 0 && number <= len(candidates) {
			return number - 1, nil
		}
		fmt.Fprintln(output, red("   Invalid selection"))
	}
}
