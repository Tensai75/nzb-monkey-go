package main

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNzbkingSignin(t *testing.T) {
	for _, test := range []struct {
		name       string
		page       string
		pageStatus int
		status     int
		result     string
		cookies    bool
		wantError  string
	}{
		{name: "success", result: `{"status":0}`, cookies: true},
		{name: "alternate success", result: `{"status":1}`, cookies: true},
		{name: "bad credentials", result: `{"status":2}`, wantError: "sign-in failed"},
		{name: "unavailable", result: `{"status":3}`, wantError: "service unavailable"},
		{name: "rate limited", status: 429, wantError: "429"},
		{name: "http failure", status: 500, wantError: "500"},
		{name: "missing cookie", result: `{"status":0}`, wantError: "authentication cookie not set"},
		{name: "missing status", result: `{}`, wantError: "missing status"},
		{name: "invalid JSON", result: `not json`, wantError: "decode sign-in response"},
		{name: "missing CSRF", page: `<input name="other">`, wantError: "could not find CSRF token"},
		{name: "page failure", pageStatus: 503, wantError: "503"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				switch request.URL.Path {
				case "/signin.html":
					if test.pageStatus != 0 {
						writer.WriteHeader(test.pageStatus)
						return
					}
					http.SetCookie(writer, &http.Cookie{Name: "csrftoken", Value: "csrf-cookie", Path: "/"})
					page := test.page
					if page == "" {
						page = `<input value="token&amp;value" type="hidden" name="csrfmiddlewaretoken">`
					}
					fmt.Fprint(writer, page)
				case "/signin/":
					if request.Method != http.MethodPost {
						t.Errorf("method = %q", request.Method)
					}
					for key, want := range map[string]string{"Origin": "https://" + request.Host, "Referer": "https://" + request.Host + "/signin.html", "X-Requested-With": "XMLHttpRequest"} {
						if got := request.Header.Get(key); got != want {
							t.Errorf("header %s = %q, want %q", key, got, want)
						}
					}
					cookie, err := request.Cookie("csrftoken")
					if err != nil || cookie.Value != "csrf-cookie" {
						t.Errorf("CSRF cookie = %v, error %v", cookie, err)
					}
					if err := request.ParseMultipartForm(1 << 20); err != nil {
						t.Errorf("parse form: %v", err)
					} else {
						for key, want := range map[string]string{"csrfmiddlewaretoken": "token&value", "currenturl": "", "user": "test-user", "current-password": "test-pass"} {
							if values, ok := request.MultipartForm.Value[key]; !ok || len(values) != 1 || values[0] != want {
								t.Errorf("form %s = %v, want %q", key, values, want)
							}
						}
					}
					if test.status != 0 {
						writer.WriteHeader(test.status)
						return
					}
					if test.cookies {
						http.SetCookie(writer, &http.Cookie{Name: "__Host-nzbking", Value: "session", Path: "/", Secure: true, HttpOnly: true})
						http.SetCookie(writer, &http.Cookie{Name: "other", Value: "value", Path: "/"})
					}
					fmt.Fprint(writer, test.result)
				case "/check":
					cookie, err := request.Cookie("__Host-nzbking")
					if err != nil || cookie.Value != "session" {
						t.Errorf("authentication cookie = %v, error %v", cookie, err)
					}
				default:
					t.Errorf("unexpected path %q", request.URL.Path)
				}
			}))
			defer server.Close()
			oldClient, oldConfig := defaultClient, conf.Nzbking
			defer func() { defaultClient, conf.Nzbking = oldClient, oldConfig }()
			jar, err := cookiejar.New(nil)
			if err != nil {
				t.Fatal(err)
			}
			defaultClient = server.Client()
			defaultClient.Jar = jar
			conf.Nzbking = NZBKing{Username: "test-user", Password: "test-pass"}
			engine := SearchEngine{signinPage: server.URL + "/signin.html", signinURL: server.URL + "/signin/"}
			err = nzbkingSignin(engine)
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("error = %v, want %q", err, test.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := loadURL(server.URL + "/check"); err != nil {
				t.Fatalf("subsequent request: %v", err)
			}
		})
	}
}

func TestNzbkingSigninRequiresCredentials(t *testing.T) {
	oldConfig := conf.Nzbking
	defer func() { conf.Nzbking = oldConfig }()
	for _, credentials := range []NZBKing{
		{},
		{Username: "user"},
		{Password: "password"},
		{Username: " ", Password: "password"},
	} {
		conf.Nzbking = credentials
		if err := nzbkingSignin(SearchEngine{}); err == nil || !strings.Contains(err.Error(), "username and password") {
			t.Errorf("credentials %#v: error = %v", credentials, err)
		}
	}
}
