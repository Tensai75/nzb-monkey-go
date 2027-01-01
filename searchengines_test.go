package main

import (
	"testing"
	"time"
)

func TestCheckRetention(t *testing.T) {
	oldIndexer, oldTime := conf.Indexer, args.Time
	t.Cleanup(func() { conf.Indexer, args.Time = oldIndexer, oldTime })

	for _, test := range []struct {
		name         string
		age          int
		useDate      bool
		maxRetention int
		wantError    bool
	}{
		{name: "within retention despite date range", age: 399, useDate: true, maxRetention: 400},
		{name: "beyond retention", age: 401, useDate: true, maxRetention: 400, wantError: true},
		{name: "date disabled", age: 401, maxRetention: 400},
		{name: "unlimited retention", age: 401, useDate: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			conf.Indexer.UseDate = test.useDate
			conf.Indexer.DateRange = 7
			args.Time = time.Now().AddDate(0, 0, -test.age)
			engine := SearchEngine{maxRetention: test.maxRetention}
			err := engine.checkRetention()
			if (err != nil) != test.wantError {
				t.Errorf("checkRetention() error = %v, wantError %v", err, test.wantError)
			}
		})
	}
}

func TestSearchReturnsRetentionError(t *testing.T) {
	oldIndexer, oldTime := conf.Indexer, args.Time
	t.Cleanup(func() { conf.Indexer, args.Time = oldIndexer, oldTime })
	conf.Indexer.UseDate = true
	args.Time = time.Now().AddDate(0, 0, -401)
	engine := SearchEngine{maxRetention: 400}

	for name, search := range map[string]func(SearchEngine, string) error{
		"html": htmlSearch,
		"json": jsonSearch,
	} {
		t.Run(name, func(t *testing.T) {
			err := search(engine, "")
			if err == nil || err.Error() != "search date is beyond the maximum retention period" {
				t.Errorf("search() error = %v, want retention error", err)
			}
		})
	}
}
