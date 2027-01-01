package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestJSONSearchCandidates(t *testing.T) {
	var response any
	if err := json.Unmarshal([]byte(`{"data":{"content":[{"id":"one","name":"First","poster":"Poster one","posted":1700000000},{"id":"two","name":"Second","poster":"Poster two","posted":1700000100}]}}`), &response); err != nil {
		t.Fatal(err)
	}
	engine := SearchEngine{jsonPathResults: "data.content.0", jsonPathId: "id", jsonPathSubject: "name", jsonPathPoster: "poster", jsonPathDate: "posted"}
	candidates := engine.jsonSearchCandidates(response)
	if len(candidates) != 2 || strings.Join(candidates[0].id, ",") != "one" || candidates[0].subject != "First" || candidates[0].poster != "Poster one" || !candidates[0].date.Equal(time.Unix(1700000000, 0)) || strings.Join(candidates[1].id, ",") != "two" || candidates[1].subject != "Second" || candidates[1].poster != "Poster two" || !candidates[1].date.Equal(time.Unix(1700000100, 0)) {
		t.Fatalf("candidates = %#v", candidates)
	}
}

func TestLoadNZBMergesCandidates(t *testing.T) {
	responses := map[string]string{
		"/one": `<nzb><head><meta type="source">first</meta></head><file poster="poster" date="1" subject="alpha"><groups><group>alt.test</group></groups><segments><segment bytes="3" number="1">segment-one</segment></segments></file></nzb>`,
		"/two": `<nzb><head><meta type="source">second</meta><meta type="extra">value</meta></head><file poster="poster" date="2" subject="alpha"><groups><group>alt.test</group></groups><segments><segment bytes="5" number="2">segment-two</segment></segments></file><file poster="other" date="3" subject="beta"><groups><group>alt.test</group></groups><segments><segment bytes="7" number="1">segment-three</segment></segments></file></nzb>`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, exists := responses[request.URL.Path]
		if !exists {
			http.NotFound(writer, request)
			return
		}
		fmt.Fprint(writer, body)
	}))
	defer server.Close()

	engine := SearchEngine{downloadURL: server.URL + "/%s"}
	merged, err := engine.loadNZB(searchCandidate{id: []string{"one", "two"}})
	if err != nil {
		t.Fatal(err)
	}
	if merged.Files.Len() != 2 || merged.TotalFiles != 2 || merged.Segments != 3 || merged.TotalSegments != 3 || merged.Bytes != 15 {
		t.Fatalf("merged totals: files=%d/%d segments=%d/%d bytes=%d", merged.Files.Len(), merged.TotalFiles, merged.Segments, merged.TotalSegments, merged.Bytes)
	}
	if len(merged.Files[0].Segments) != 2 || merged.Files[0].Segments[0].Id != "segment-one" || merged.Files[0].Segments[1].Id != "segment-two" {
		t.Errorf("merged duplicate file segments = %#v", merged.Files[0].Segments)
	}
	if merged.Meta["source"] != "first" || merged.Meta["extra"] != "value" {
		t.Errorf("merged metadata = %#v", merged.Meta)
	}
}

func TestFilterCandidatesGroupsByPoster(t *testing.T) {
	oldIndexer := conf.Indexer
	t.Cleanup(func() { conf.Indexer = oldIndexer })
	conf.Indexer.MergeSamePosterResults = true

	candidates := []searchCandidate{
		{id: []string{"one"}, date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), subject: "First", poster: "poster-a"},
		{id: []string{"two"}, subject: "Second", poster: "poster-b"},
		{id: []string{"three", "four"}, date: time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC), subject: "Last duplicate", poster: "poster-a"},
		{id: []string{"unknown-one"}, subject: "Unknown one"},
		{id: []string{"unknown-two"}, subject: "Unknown two"},
	}

	filtered := filterCandidates(candidates)
	if len(filtered) != 4 {
		t.Fatalf("filtered candidates = %#v, want 4 candidates", filtered)
	}
	if strings.Join(filtered[0].id, ",") != "one,three,four" || filtered[0].subject != "Last duplicate" || !filtered[0].date.Equal(time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)) || filtered[0].poster != "poster-a" {
		t.Errorf("first grouped candidate = %#v", filtered[0])
	}
	if strings.Join(filtered[1].id, ",") != "two" || filtered[1].subject != "Second" || filtered[1].poster != "poster-b" {
		t.Errorf("second candidate = %#v", filtered[1])
	}
	if strings.Join(filtered[2].id, ",") != "unknown-one" || strings.Join(filtered[3].id, ",") != "unknown-two" {
		t.Errorf("candidates without posters were grouped: %#v", filtered[2:])
	}
}

func TestJSONSearchCandidatesCustomPaths(t *testing.T) {
	var response any
	if err := json.Unmarshal([]byte(`{"results":{"items":[{"meta":{"key":42,"labels":["Custom subject"],"poster":"Custom poster","time":"2025-12-11T12:00:00Z"}},{"meta":{"key":"second","time":"1700000000"}},{"meta":{"labels":["No ID"]}}]}}`), &response); err != nil {
		t.Fatal(err)
	}
	engine := SearchEngine{jsonPathResults: "results.items", jsonPathId: "meta.key", jsonPathSubject: "meta.labels.0", jsonPathPoster: "meta.poster", jsonPathDate: "meta.time"}
	candidates := engine.jsonSearchCandidates(response)
	if len(candidates) != 2 {
		t.Fatalf("candidates = %#v", candidates)
	}
	if strings.Join(candidates[0].id, ",") != "42" || candidates[0].subject != "Custom subject" || candidates[0].poster != "Custom poster" || candidates[0].date.Format(time.RFC3339) != "2025-12-11T12:00:00Z" {
		t.Errorf("first candidate = %#v", candidates[0])
	}
	if strings.Join(candidates[1].id, ",") != "second" || candidates[1].subject != "second" || !candidates[1].date.Equal(time.Unix(1700000000, 0)) {
		t.Errorf("second candidate = %#v", candidates[1])
	}
	engine.jsonPathDate = "meta.missing"
	if result := engine.jsonSearchCandidates(response); !result[0].date.IsZero() {
		t.Errorf("missing date = %v", result[0].date)
	}
}

func TestHTMLSearchCandidates(t *testing.T) {
	body := `<a href="/details/first">First &amp; <b>subject</b></a><a href="/details/second">Second subject</a>`
	engine := SearchEngine{regexString: `href="\/details\/([^"]+)"`, groupNoId: 1}
	candidates, err := engine.htmlSearchCandidates(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 2 || strings.Join(candidates[0].id, ",") != "first" || candidates[0].subject != "First & subject" || strings.Join(candidates[1].id, ",") != "second" || candidates[1].subject != "Second subject" {
		t.Fatalf("candidates = %#v", candidates)
	}
	engine.groupNoId = 2
	if _, err := engine.htmlSearchCandidates(body); err == nil {
		t.Fatal("expected invalid group error")
	}
}

func TestNZBKingSearchCandidates(t *testing.T) {
	body := `<div class='search-subject'>First &amp; subject<br><a href="/nzb:first/">NZB</a><img src="/poster/poster-first"><div class='search-age'>7</div></div><div class='search-subject'>Second subject<br><a href="/nzb:second/">NZB</a><img src="/poster/poster-second"><div class='search-age'>14</div></div>`
	engine := searchEngines["nzbking"]
	candidates, err := engine.htmlSearchCandidates(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 2 || strings.Join(candidates[0].id, ",") != "first" || candidates[0].subject != "First & subject" || candidates[0].poster != "poster-first" || strings.Join(candidates[1].id, ",") != "second" || candidates[1].subject != "Second subject" || candidates[1].poster != "poster-second" {
		t.Fatalf("candidates = %#v", candidates)
	}
}

func TestHTMLSearchCandidatesConfiguredGroups(t *testing.T) {
	body := `<a href="/details/first" data-date="2025-12-11" data-poster="poster-first">First &amp; subject</a><a href="/details/second" data-date="1700000000" data-poster="poster-second">Second</a>`
	engine := SearchEngine{regexString: `href="/details/([^\"]+)" data-date="([^\"]+)" data-poster="([^\"]+)">([^<]+)`, groupNoId: 1, groupNoDate: 2, groupNoPoster: 3, groupNoSubject: 4}
	candidates, err := engine.htmlSearchCandidates(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 2 || strings.Join(candidates[0].id, ",") != "first" || candidates[0].subject != "First & subject" || candidates[0].poster != "poster-first" || candidates[0].date.Format(time.DateOnly) != "2025-12-11" || strings.Join(candidates[1].id, ",") != "second" || candidates[1].subject != "Second" || candidates[1].poster != "poster-second" || !candidates[1].date.Equal(time.Unix(1700000000, 0)) {
		t.Fatalf("candidates = %#v", candidates)
	}
	engine.groupNoDate = 5
	if _, err := engine.htmlSearchCandidates(body); err == nil {
		t.Fatal("expected invalid group error")
	}
}

func TestHTMLSearchCandidatesRelativeDates(t *testing.T) {
	for _, test := range []struct {
		name       string
		dateFormat string
		value      string
		days       int
		hours      time.Duration
	}{
		{name: "relative day", dateFormat: "relativeDay", value: "7", days: 7},
		{name: "singular day", dateFormat: "relativeDayHour", value: "1 day", days: 1},
		{name: "plural days", dateFormat: "relativeDayHour", value: "12 days", days: 12},
		{name: "singular hour", dateFormat: "relativeDayHour", value: "1 hour", hours: time.Hour},
		{name: "plural hours", dateFormat: "relativeDayHour", value: "14 hours", hours: 14 * time.Hour},
	} {
		t.Run(test.name, func(t *testing.T) {
			engine := SearchEngine{regexString: `id="([^"]+)" age="([^"]+)"`, groupNoId: 1, groupNoDate: 2, dateFormat: test.dateFormat}
			before := time.Now()
			candidates, err := engine.htmlSearchCandidates(fmt.Sprintf(`id="result" age="%s"`, test.value))
			after := time.Now()
			if err != nil || len(candidates) != 1 {
				t.Fatalf("candidates = %#v, error = %v", candidates, err)
			}
			earliest := before.AddDate(0, 0, -test.days).Add(-test.hours)
			latest := after.AddDate(0, 0, -test.days).Add(-test.hours)
			if candidates[0].date.Before(earliest) || candidates[0].date.After(latest) {
				t.Errorf("date = %v, want between %v and %v", candidates[0].date, earliest, latest)
			}
		})
	}
}

func TestBinsearchMultiDigitAge(t *testing.T) {
	body := `<a href="/details/first">First</a><a href="/search?poster=poster-first">Poster</a><span>12 days</span><a href="/details/second">Second</a><a href="/search?poster=poster-second">Poster</a><span>14 hours</span>`
	engine := searchEngines["binsearch"]
	candidates, err := engine.htmlSearchCandidates(body)
	if err != nil || len(candidates) != 2 || candidates[0].poster != "poster-first" || candidates[1].poster != "poster-second" || candidates[0].date.IsZero() || candidates[1].date.IsZero() {
		t.Fatalf("candidates = %#v, error = %v", candidates, err)
	}
}

func TestHTMLSearchCandidatesDateFormats(t *testing.T) {
	for _, test := range []struct {
		name       string
		dateFormat string
		value      string
		want       time.Time
	}{
		{name: "unix", dateFormat: "unix timestamp", value: "1700000000", want: time.Unix(1700000000, 0)},
		{name: "custom layout", dateFormat: "02.01.2006", value: "11.12.2025", want: time.Date(2025, 12, 11, 0, 0, 0, 0, time.UTC)},
		{name: "invalid relative unit", dateFormat: "relativeDayHour", value: "2 weeks"},
		{name: "negative relative age", dateFormat: "relativeDayHour", value: "-2 days"},
		{name: "invalid relative day", dateFormat: "relativeDay", value: "not a day"},
	} {
		t.Run(test.name, func(t *testing.T) {
			engine := SearchEngine{regexString: `id="([^"]+)" age="([^"]+)"`, groupNoId: 1, groupNoDate: 2, dateFormat: test.dateFormat}
			candidates, err := engine.htmlSearchCandidates(fmt.Sprintf(`id="result" age="%s"`, test.value))
			if err != nil || len(candidates) != 1 || !candidates[0].date.Equal(test.want) {
				t.Errorf("candidates = %#v, error = %v, want date %v", candidates, err, test.want)
			}
		})
	}
}

func TestSelectSearchCandidate(t *testing.T) {
	oldIndexer := conf.Indexer
	t.Cleanup(func() { conf.Indexer = oldIndexer })
	candidates := []searchCandidate{{id: []string{"1"}, subject: "First"}, {id: []string{"2"}, subject: "Second"}}
	for _, test := range []struct {
		name    string
		prompt  bool
		input   string
		wantID  string
		wantErr bool
	}{
		{name: "automatic first", wantID: "1"},
		{name: "select second", prompt: true, input: "2\n", wantID: "2"},
		{name: "retry invalid", prompt: true, input: "3\n2\n", wantID: "2"},
		{name: "ignore all", prompt: true, input: "x\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			conf.Indexer.PromptForMultipleResults = test.prompt
			var output bytes.Buffer
			inputs := strings.Split(test.input, "\n")
			readInput := func() string {
				value := inputs[0]
				inputs = inputs[1:]
				return value
			}
			got, err := selectSearchCandidate(candidates, readInput, &output)
			gotID := strings.Join(got.id, ",")
			if gotID != test.wantID || (err != nil) != test.wantErr {
				t.Errorf("selection = %#v, error = %v", got, err)
			}
			if test.prompt && (!strings.Contains(output.String(), "First") || !strings.Contains(output.String(), "Second")) {
				t.Errorf("missing subjects in output: %q", output.String())
			}
		})
	}
}

func TestSelectSearchCandidateLimit(t *testing.T) {
	oldIndexer := conf.Indexer
	t.Cleanup(func() { conf.Indexer = oldIndexer })
	conf.Indexer.PromptForMultipleResults = true
	candidates := make([]searchCandidate, 11)
	for index := range candidates {
		candidates[index].id = []string{fmt.Sprintf("id-%d", index+1)}
		candidates[index].subject = fmt.Sprintf("Subject %d", index+1)
	}
	inputs := []string{"11", "10"}
	var output bytes.Buffer
	selected, err := selectSearchCandidate(candidates, func() string {
		input := inputs[0]
		inputs = inputs[1:]
		return input
	}, &output)
	if err != nil || selected.subject != "Subject 10" || len(inputs) != 0 {
		t.Fatalf("selection = %#v, error = %v, remaining inputs = %v", selected, err, inputs)
	}
	if strings.Contains(output.String(), "Subject 11") || !strings.Contains(output.String(), "Subject 10") {
		t.Fatalf("unexpected selection list: %q", output.String())
	}
}

func TestEasynewsGroups(t *testing.T) {
	groups, err := checkResponse([]byte(`{"data":[{"0":"a","2":".rar","7":"poster one","subject":"First subject","10":"first file","19":"one"},{"0":"b","2":".rar","7":"poster two","subject":"Second subject","10":"second file","19":"two"},{"0":"c","2":".rar","7":"poster one","subject":"Another subject","10":"third file","19":"one"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 || len(groups[0]) != 2 || len(groups[1]) != 1 || groups[0][1].ID != "c" || groups[1][0].ID != "b" {
		t.Fatalf("groups = %#v", groups)
	}
	candidates := easynewsCandidates(groups)
	if candidates[0].subject != "First subject" || candidates[0].poster != "poster one" || candidates[1].subject != "Second subject" || candidates[1].poster != "poster two" {
		t.Fatalf("candidates = %#v", candidates)
	}
}

func TestEasynewsCandidatesMissingSubjects(t *testing.T) {
	groups := [][]easynewsResult{
		{{SetID: "one", Extension: "rar"}, {FileName: "First available subject"}},
		{{SetID: "two", Extension: "rar"}, {FileName: "archive", Extension: ".rar"}},
		{{SetID: "three", Extension: "rar"}},
	}
	candidates := easynewsCandidates(groups)
	for index, want := range []string{"", "", ""} {
		if candidates[index].subject != want {
			t.Errorf("candidate %d = %q, want %q", index, candidates[index].subject, want)
		}
	}
}

func TestEasynewsSelectedGroupDownload(t *testing.T) {
	oldIndexer, oldArgs, oldStdin := conf.Indexer, args, os.Stdin
	t.Cleanup(func() { conf.Indexer, args, os.Stdin = oldIndexer, oldArgs, oldStdin })
	conf.Indexer.UseDate = false
	conf.Indexer.PromptForMultipleResults = true
	conf.Indexer.MergeSamePosterResults = true
	var downloaded []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/search" {
			fmt.Fprint(writer, `{"data":[{"0":"a","2":".rar","7":"same poster","subject":"First subject","10":"first","19":"one","sig":"a"},{"0":"b","2":".rar","7":"same poster","subject":"Second subject","10":"second","19":"two","sig":"b"},{"0":"c","2":".rar","7":"same poster","subject":"Another subject","10":"third","19":"one","sig":"c"}]}`)
			return
		}
		if err := request.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse form: %v", err)
			return
		}
		downloaded = []string{request.FormValue("0&sig=a"), request.FormValue("1&sig=c"), request.FormValue("2&sig=b")}
		fmt.Fprint(writer, "invalid NZB")
	}))
	defer server.Close()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if _, err := writer.WriteString("1\n"); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	os.Stdin = reader
	err = easynewsSearch(SearchEngine{searchURL: server.URL + "/search?", downloadURL: server.URL + "/download"}, "test")
	if err == nil || len(downloaded) != 3 || !strings.HasPrefix(downloaded[0], "a|") || !strings.HasPrefix(downloaded[1], "c|") || !strings.HasPrefix(downloaded[2], "b|") {
		t.Fatalf("downloaded = %v, error = %v", downloaded, err)
	}
}

func TestSearchCandidateDownloads(t *testing.T) {
	oldIndexer, oldArgs, oldStdin := conf.Indexer, args, os.Stdin
	t.Cleanup(func() { conf.Indexer, args, os.Stdin = oldIndexer, oldArgs, oldStdin })
	conf.Indexer.UseDate = false
	conf.Indexer.PromptForMultipleResults = true
	for _, test := range []struct {
		name     string
		response string
		search   func(SearchEngine, string) error
		input    string
		wantPath string
	}{
		{name: "HTML second", response: `<a href="/details/one">First</a><a href="/details/two">Second</a>`, search: htmlSearch, input: "2\n", wantPath: "/download/two"},
		{name: "HTML ignored", response: `<a href="/details/one">First</a><a href="/details/two">Second</a>`, search: htmlSearch, input: "X\n"},
		{name: "JSON second", response: `{"data":{"content":[{"id":"one","name":"First"},{"id":"two","name":"Second"}]}}`, search: jsonSearch, input: "2\n", wantPath: "/download/two"},
		{name: "JSON ignored", response: `{"data":{"content":[{"id":"one","name":"First"},{"id":"two","name":"Second"}]}}`, search: jsonSearch, input: "X\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var downloadPath string
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.URL.Path == "/search" {
					fmt.Fprint(writer, test.response)
					return
				}
				downloadPath = request.URL.Path
				fmt.Fprint(writer, "invalid NZB")
			}))
			defer server.Close()
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			if _, err := writer.WriteString(test.input); err != nil {
				t.Fatal(err)
			}
			writer.Close()
			os.Stdin = reader
			engine := SearchEngine{searchURL: server.URL + "/search?q=%s", downloadURL: server.URL + "/download/%s", regexString: `href="\/details\/([^"]+)"`, groupNoId: 1, jsonPathResults: "data.content.0", jsonPathId: "id", jsonPathSubject: "name", jsonPathDate: "posted"}
			err = test.search(engine, "test")
			if downloadPath != test.wantPath || (err != nil) != (test.wantPath != "") {
				t.Errorf("download path = %q, error = %v", downloadPath, err)
			}
		})
	}
}
