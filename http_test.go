package main

import (
	"net/url"
	"strings"
	"testing"
)

// errors of a failed request must not leak credentials into logs - net/http
// errors embed the full URL, and the target APIs pass keys and passwords
// in the query string
func TestRequestRedactsCredentials(t *testing.T) {
	// an unreachable target: the connection error carries the URL
	conf.Sabnzbd = SABnzbd{
		Host:    "127.0.0.1",
		Port:    1,
		Timeout: 5,
		Nzbkey:  "TOPSECRET+KEY/1",
	}
	query := make(url.Values)
	query.Add("apikey", conf.Sabnzbd.Nzbkey)
	_, err := request(conf.Sabnzbd, "GET", "api", nil, query, nil, "")
	if err == nil {
		t.Fatal("expected connection error, got nil")
	}
	if strings.Contains(err.Error(), conf.Sabnzbd.Nzbkey) || strings.Contains(err.Error(), url.QueryEscape(conf.Sabnzbd.Nzbkey)) {
		t.Fatalf("apikey leaked into error in raw or escaped form: %s", err.Error())
	}
	if !strings.Contains(err.Error(), "***") {
		t.Fatalf("redaction marker missing in error: %s", err.Error())
	}
}
