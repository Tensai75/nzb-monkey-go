package main

import (
	"errors"
	"fmt"
	"net/http"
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

func TestDoRequestDoesNotExposeURLSecrets(t *testing.T) {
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
			_, err := doRequest(client, http.MethodPost, test.url, nil, "", nil)
			if err == nil {
				t.Fatal("expected request error")
			}
			for _, secret := range []string{"test-user", "test-pass", "test-key", "test-password", "apikey=", "password="} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("request error exposed URL data: %q", secret)
				}
			}
			if test.err != nil && !errors.Is(err, cause) {
				t.Errorf("request error lost its cause: %v", err)
			}
		})
	}
}
