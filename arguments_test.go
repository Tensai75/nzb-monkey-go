package main

import (
	"testing"
	"time"
)

func TestCheckArgumentsDateUsesUTCStartOfDay(t *testing.T) {
	previousArgs := args
	t.Cleanup(func() { args = previousArgs })
	previousLocal := time.Local
	t.Cleanup(func() { time.Local = previousLocal })
	time.Local = time.FixedZone("test", -8*60*60)

	for _, input := range []Args{
		{Header: "test", Date: "10.03.2024"},
		{Nzblnk: "nzblnk://?h=test&d=10.03.2024"},
	} {
		args.Args = input
		checkArguments()

		want := time.Date(2024, time.March, 10, 0, 0, 0, 0, time.UTC).Unix()
		if args.UnixDate != want {
			t.Errorf("UnixDate = %d, want UTC start of day %d", args.UnixDate, want)
		}
	}
}

func TestParseNzblnk(t *testing.T) {
	link, err := parseNzblnk("nzblnk://?t=some+title&h=some+header&p=secret&g=a.b.test&g=alt.binaries.misc&d=1700000000")
	if err != nil {
		t.Fatalf("parseNzblnk failed: %v", err)
	}
	if link.header != "some header" {
		t.Errorf("header = %q", link.header)
	}
	if link.title != "some title" {
		t.Errorf("title = %q", link.title)
	}
	if link.password != "secret" {
		t.Errorf("password = %q", link.password)
	}
	if len(link.groups) != 2 || link.groups[0] != "a.b.test" || link.groups[1] != "alt.binaries.misc" {
		t.Errorf("groups = %v", link.groups)
	}
	if link.date != "1700000000" {
		t.Errorf("date = %q", link.date)
	}
}

func TestParseNzblnkRejectsWrongScheme(t *testing.T) {
	for _, raw := range []string{
		"https://example.invalid/?h=abc",
		"--config=/tmp/config?h=abc",
		"not-a-uri?h=abc",
	} {
		if _, err := parseNzblnk(raw); err == nil {
			t.Errorf("parseNzblnk(%q) succeeded, want scheme error", raw)
		}
	}
	for _, raw := range []string{"nzblnk:?h=abc", "nzblnk://?h=abc"} {
		if _, err := parseNzblnk(raw); err != nil {
			t.Errorf("parseNzblnk(%q) failed: %v", raw, err)
		}
	}
}

func TestParseNzblnkGroupSplitting(t *testing.T) {
	// groups can be repeated, comma-, semicolon- or space-separated (the
	// separators percent-encoded in the URI); empty parts must not
	// produce empty group entries
	link, err := parseNzblnk("nzblnk://?h=abc&g=a.b.one,a.b.two&g=&g=a.b.three%3Ba.b.four%20a.b.five")
	if err != nil {
		t.Fatalf("parseNzblnk failed: %v", err)
	}
	want := []string{"a.b.one", "a.b.two", "a.b.three", "a.b.four", "a.b.five"}
	if len(link.groups) != len(want) {
		t.Fatalf("groups = %v, want %v", link.groups, want)
	}
	for i, g := range want {
		if link.groups[i] != g {
			t.Errorf("groups[%d] = %q, want %q", i, link.groups[i], g)
		}
	}
}
