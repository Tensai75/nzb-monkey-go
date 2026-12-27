package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type failingTransport struct {
	err error
}

func (transport failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, transport.err
}

func TestDoRequestReportsUnderlyingError(t *testing.T) {
	cause := errors.New("simulated connection failure")
	const rawURL = "http://test-user:test-pass@127.0.0.1:8080/api?apikey=test-key&password=test-password"
	for _, test := range []struct {
		name string
		url  string
		err  error
	}{
		{name: "connection failure", url: rawURL, err: cause},
		{name: "nested URL error", url: rawURL, err: fmt.Errorf("transport: %w", &url.Error{Op: "Get", URL: rawURL, Err: cause})},
		{name: "invalid request URL", url: rawURL + "#%zz"},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &http.Client{Transport: failingTransport{err: test.err}}
			_, _, err := doRequest(client, http.MethodPost, test.url, nil, "", nil)
			if err == nil {
				t.Fatal("expected request error")
			}
			if test.err != nil && !errors.Is(err, cause) {
				t.Errorf("request error lost its cause: %v", err)
			}
		})
	}
}

func TestHTTPHelpersReturnHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("X-Response", request.Method)
		if request.URL.Path == "/failure" {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		fmt.Fprint(writer, "response")
	}))
	defer server.Close()
	if defaultClient.Jar == nil {
		t.Fatal("default client has no cookie jar")
	}
	body, headers, err := loadURL(server.URL)
	if err != nil || body != "response" || headers.Get("X-Response") != http.MethodGet {
		t.Errorf("loadURL: body = %q, headers = %v, error = %v", body, headers, err)
	}
	bytesBody, headers, err := loadURLWithHeaders(server.URL, nil)
	if err != nil || string(bytesBody) != "response" || headers.Get("X-Response") != http.MethodGet {
		t.Errorf("loadURLWithHeaders: body = %q, headers = %v, error = %v", bytesBody, headers, err)
	}
	bytesBody, headers, err = postURLWithHeaders(server.URL, strings.NewReader("request"), "text/plain", nil)
	if err != nil || string(bytesBody) != "response" || headers.Get("X-Response") != http.MethodPost {
		t.Errorf("postURLWithHeaders: body = %q, headers = %v, error = %v", bytesBody, headers, err)
	}
	_, headers, err = loadURL(server.URL + "/failure")
	if err == nil || headers.Get("X-Response") != http.MethodGet {
		t.Errorf("failed request: headers = %v, error = %v", headers, err)
	}
}
