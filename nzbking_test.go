package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const nzbKingTestNZB = `<?xml version="1.0" encoding="UTF-8"?>
<nzb xmlns="http://www.newzbin.com/DTD/nzb/nzb-1.1.dtd">
<file poster="tester" date="1234567890" subject="test [1/3] file (1/5)">
<groups><group>alt.binaries.test</group></groups>
<segments><segment bytes="100" number="1">seg1@news</segment></segments>
</file>
</nzb>`

const (
	nzbKingTestUser      = "nzbking-user"
	nzbKingTestPassword  = "nzbking-password"
	nzbKingTestCSRFToken = "test-csrf-token"
	nzbKingTestCSRFValue = "test-csrf-cookie"
	nzbKingTestAuthValue = "test-auth-cookie"
)

type nzbKingFakeOptions struct {
	signinHTTPStatus  int
	signinJSONStatus  int
	omitCSRF          bool
	invalidSigninJSON bool
	omitAuthCookie    bool
	searchBody        string
	paywallOnce       bool
	alwaysPaywall     bool
}

type nzbKingFake struct {
	server        *httptest.Server
	signinPages   atomic.Int32
	signinPosts   atomic.Int32
	searches      atomic.Int32
	downloads     atomic.Int32
	paywallOnce   atomic.Bool
	alwaysPaywall atomic.Bool
}

func newNZBKingFake(t *testing.T, options nzbKingFakeOptions) *nzbKingFake {
	t.Helper()
	if options.signinHTTPStatus == 0 {
		options.signinHTTPStatus = http.StatusOK
	}
	if options.searchBody == "" {
		options.searchBody = `<div class="search-result"><a href="/details:abc123/">Details</a></div>`
	}
	fake := &nzbKingFake{}
	fake.paywallOnce.Store(options.paywallOnce)
	fake.alwaysPaywall.Store(options.alwaysPaywall)

	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/signin.html":
			fake.signinPages.Add(1)
			w.Header().Add("Set-Cookie", "__Host-nzbking-csrf="+nzbKingTestCSRFValue+"; Path=/")
			if options.omitCSRF {
				fmt.Fprint(w, `<html><form method="post" action="/signin/"></form></html>`)
				return
			}
			fmt.Fprintf(w, `<html><form method="post" action="/signin/"><input type="hidden" name="csrfmiddlewaretoken" value="%s"></form></html>`, nzbKingTestCSRFToken)
		case "/signin/":
			fake.signinPosts.Add(1)
			if r.Method != http.MethodPost {
				t.Errorf("sign-in method = %s, want POST", r.Method)
			}
			if got := r.Header.Get("X-Requested-With"); got != "XMLHttpRequest" {
				t.Errorf("X-Requested-With = %q, want XMLHttpRequest", got)
			}
			if got, want := r.Header.Get("Referer"), "http://"+r.Host+"/signin.html"; got != want {
				t.Errorf("Referer = %q, want %q", got, want)
			}
			if got, want := r.Header.Get("Origin"), "http://"+r.Host; got != want {
				t.Errorf("Origin = %q, want %q", got, want)
			}
			if _, err := r.Cookie("__Host-nzbking-csrf"); err != nil {
				t.Errorf("sign-in request did not include the CSRF cookie")
			}
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("sign-in form is not valid multipart data: %v", err)
				http.Error(w, "bad form", http.StatusBadRequest)
				return
			}
			for field, want := range map[string]string{
				"csrfmiddlewaretoken": nzbKingTestCSRFToken,
				"currenturl":          "",
				"user":                nzbKingTestUser,
				"current-password":    nzbKingTestPassword,
			} {
				if got := r.PostFormValue(field); got != want {
					t.Errorf("sign-in field %s = %q, want %q", field, got, want)
				}
			}
			if options.signinHTTPStatus != http.StatusOK {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(options.signinHTTPStatus)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if options.invalidSigninJSON {
				fmt.Fprint(w, `not-json`)
				return
			}
			status := options.signinJSONStatus
			if status == 0 || status == 1 {
				if !options.omitAuthCookie {
					w.Header().Add("Set-Cookie", nzbKingAuthCookie+"="+nzbKingTestAuthValue+"; Path=/")
				}
			}
			fmt.Fprintf(w, `{"status":%d}`, status)
		case "/":
			if r.URL.Query().Get("q") == "" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			fake.searches.Add(1)
			_, authErr := r.Cookie(nzbKingAuthCookie)
			paywall := authErr != nil || fake.alwaysPaywall.Load() || fake.paywallOnce.CompareAndSwap(true, false)
			if paywall {
				fmt.Fprint(w, `<div class="search-result"><span class="button button-disabled">NZB</span><span class="paywall-muted">A free account and sign-in are required. <a href="/signin.html">Sign in</a></span></div>`)
				return
			}
			fmt.Fprint(w, options.searchBody)
		case "/nzb:abc123/":
			fake.downloads.Add(1)
			if _, err := r.Cookie(nzbKingAuthCookie); err != nil {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			fmt.Fprint(w, nzbKingTestNZB)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	return fake
}

func (fake *nzbKingFake) close() {
	fake.server.Close()
}

func (fake *nzbKingFake) engine() SearchEngine {
	engine := searchEngines["nzbking"]
	engine.searchURL = fake.server.URL + "/?q=%s"
	engine.downloadURL = fake.server.URL + "/nzb:%s/"
	return engine
}

func setupNZBKingTest(t *testing.T) {
	t.Helper()
	originalArgs, originalConf, originalResults := args, conf, results
	t.Cleanup(func() {
		args, conf, results = originalArgs, originalConf, originalResults
		resetNZBKingSession()
	})
	args = struct{ Args }{Args: Args{Header: "test", Title: "test"}}
	conf = Configuration{}
	conf.Nzbcheck = NZBcheck{BestNZB: true, MaxMissingFiles: 99, MaxMissingSegmentsPercent: 100}
	conf.General.Targets = nil
	conf.Nzbking = NZBKing{Username: nzbKingTestUser, Password: nzbKingTestPassword}
	results = nil
	resetNZBKingSession()
}

func TestNZBKingSearchRequiresCredentials(t *testing.T) {
	setupNZBKingTest(t)
	conf.Nzbking = NZBKing{}
	fake := newNZBKingFake(t, nzbKingFakeOptions{})
	defer fake.close()

	err := nzbkingSearch(fake.engine(), "NZBKing")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "requires a free account") || !strings.Contains(err.Error(), "[NZBKING]") {
		t.Errorf("error = %q, want an actionable credential error", err.Error())
	}
	if fake.signinPages.Load() != 0 || fake.searches.Load() != 0 {
		t.Error("NZBKing was called despite missing credentials")
	}
}

func TestNZBKingSearchSignsInAndReusesSession(t *testing.T) {
	setupNZBKingTest(t)
	fake := newNZBKingFake(t, nzbKingFakeOptions{})
	defer fake.close()
	engine := fake.engine()

	for i := range 2 {
		if err := nzbkingSearch(engine, "NZBKing"); err != nil {
			t.Fatalf("search %d returned an error: %v", i+1, err)
		}
	}

	if got := fake.signinPosts.Load(); got != 1 {
		t.Errorf("sign-in posts = %d, want 1 reused session", got)
	}
	if got := fake.searches.Load(); got != 2 {
		t.Errorf("searches = %d, want 2", got)
	}
	if got := fake.downloads.Load(); got != 2 {
		t.Errorf("downloads = %d, want 2", got)
	}
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}
}

func TestNZBKingSearchReauthenticatesRejectedSession(t *testing.T) {
	setupNZBKingTest(t)
	fake := newNZBKingFake(t, nzbKingFakeOptions{paywallOnce: true})
	defer fake.close()

	if err := nzbkingSearch(fake.engine(), "NZBKing"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := fake.signinPosts.Load(); got != 2 {
		t.Errorf("sign-in posts = %d, want 2 after the rejected session", got)
	}
	if got := fake.searches.Load(); got != 2 {
		t.Errorf("searches = %d, want initial attempt plus retry", got)
	}
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
}

func TestNZBKingSearchPersistentPaywallFails(t *testing.T) {
	setupNZBKingTest(t)
	fake := newNZBKingFake(t, nzbKingFakeOptions{alwaysPaywall: true})
	defer fake.close()

	err := nzbkingSearch(fake.engine(), "NZBKing")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "authentication expired or was not accepted") {
		t.Errorf("error = %q, want authentication failure", err.Error())
	}
	if got := fake.signinPosts.Load(); got != 2 {
		t.Errorf("sign-in posts = %d, want 2", got)
	}
}

func TestNZBKingSearchReportsInvalidCredentialsWithoutSecrets(t *testing.T) {
	setupNZBKingTest(t)
	fake := newNZBKingFake(t, nzbKingFakeOptions{signinJSONStatus: 2})
	defer fake.close()

	err := nzbkingSearch(fake.engine(), "NZBKing")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "check username and password") {
		t.Errorf("error = %q, want invalid-credentials message", err.Error())
	}
	for _, secret := range []string{nzbKingTestUser, nzbKingTestPassword, nzbKingTestCSRFToken, nzbKingTestCSRFValue, nzbKingTestAuthValue} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("secret %q leaked into error: %s", secret, err.Error())
		}
	}
	if got := fake.searches.Load(); got != 0 {
		t.Errorf("searches = %d, want 0 after failed sign-in", got)
	}

	// Invalid credentials are backed off as well so repeated service requests do
	// not hammer the sign-in endpoint.
	if err := nzbkingSearch(fake.engine(), "NZBKing"); err == nil {
		t.Fatal("second attempt succeeded, want invalid-credentials error")
	}
	if got := fake.signinPosts.Load(); got != 1 {
		t.Errorf("sign-in posts = %d, want 1 because invalid credentials use backoff", got)
	}
}

func TestNZBKingSigninFailureResponses(t *testing.T) {
	cases := []struct {
		name    string
		options nzbKingFakeOptions
		want    string
	}{
		{"missing csrf token", nzbKingFakeOptions{omitCSRF: true}, "CSRF token"},
		{"invalid json", nzbKingFakeOptions{invalidSigninJSON: true}, "invalid response"},
		{"json service unavailable", nzbKingFakeOptions{signinJSONStatus: 3}, "service unavailable"},
		{"http service unavailable", nzbKingFakeOptions{signinHTTPStatus: http.StatusServiceUnavailable}, "service unavailable"},
		{"missing auth cookie", nzbKingFakeOptions{omitAuthCookie: true}, "authentication cookie not set"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupNZBKingTest(t)
			fake := newNZBKingFake(t, tc.options)
			defer fake.close()

			err := nzbkingSearch(fake.engine(), "NZBKing")
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func TestNZBKingSigninRateLimitBackoff(t *testing.T) {
	setupNZBKingTest(t)
	fake := newNZBKingFake(t, nzbKingFakeOptions{signinHTTPStatus: http.StatusTooManyRequests})
	defer fake.close()
	engine := fake.engine()

	for i := range 2 {
		err := nzbkingSearch(engine, "NZBKing")
		if err == nil {
			t.Fatalf("attempt %d succeeded, want rate-limit error", i+1)
		}
		if !strings.Contains(err.Error(), "too many sign-in attempts") {
			t.Errorf("attempt %d error = %q, want rate-limit message", i+1, err.Error())
		}
	}
	if got := fake.signinPosts.Load(); got != 1 {
		t.Errorf("sign-in posts = %d, want 1 because the second attempt uses backoff", got)
	}
}

func TestNZBKingNoResults(t *testing.T) {
	setupNZBKingTest(t)
	fake := newNZBKingFake(t, nzbKingFakeOptions{searchBody: `<html><div class="search-results"></div></html>`})
	defer fake.close()

	err := nzbkingSearch(fake.engine(), "NZBKing")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "no results found") {
		t.Errorf("error = %q, want no results found", err.Error())
	}
}

func TestExtractNZBKingResultID(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantID  string
		wantErr string
	}{
		{"details link", `<a href="/details:abc-123._DEF/">Details</a>`, "abc-123._DEF", ""},
		{"single quotes", `<a href='/details:abc123/'>Details</a>`, "abc123", ""},
		{"uppercase href", `<a HREF="/details:abc123/">Details</a>`, "abc123", ""},
		{"legacy nzb link", `<a href="/nzb:legacy123/">NZB</a>`, "legacy123", ""},
		{"invalid characters", `<a href="/details:abc%2Fdef/">Details</a>`, "", "invalid characters"},
		{"no link", `<html>no results</html>`, "", "no results found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id, err := extractNZBKingResultID(tc.body)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if id != tc.wantID {
					t.Errorf("id = %q, want %q", id, tc.wantID)
				}
				return
			}
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestLoadConfigNZBKingCredentials(t *testing.T) {
	originalConf, originalConfFile, originalArgs := conf, confFile, args
	t.Cleanup(func() {
		conf, confFile, args = originalConf, originalConfFile, originalArgs
		resetNZBKingSession()
	})
	args = struct{ Args }{}
	configPath := filepath.Join(t.TempDir(), "config.txt")
	config := `
[GENERAL]
target = "EXECUTE"

[SEARCHENGINES]
nzbking = 1

[NZBKING]
username = "user"
password = "pass"
`
	if err := os.WriteFile(configPath, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	confFile = configPath
	loadConfig()

	if conf.Nzbking.Username != "user" || conf.Nzbking.Password != "pass" {
		t.Errorf("Nzbking = %+v, want configured credentials", conf.Nzbking)
	}
}

func TestDefaultConfigIncludesNZBKing(t *testing.T) {
	config := defaultConfig()
	if !strings.Contains(config, "[NZBKING]") {
		t.Error("default config does not contain the [NZBKING] section")
	}
	if !strings.Contains(config, "a free account is required") {
		t.Error("default config does not document the NZBKing account requirement")
	}
}
