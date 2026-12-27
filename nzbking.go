package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

func nzbkingSearch(engine SearchEngine, name string) error {
	if err := nzbkingSignin(engine); err != nil {
		return fmt.Errorf("sign-in failed: %w", err)
	}
	return htmlSearch(engine, name)
}

func nzbkingSignin(engine SearchEngine) error {
	if strings.TrimSpace(conf.Nzbking.Username) == "" || conf.Nzbking.Password == "" {
		return fmt.Errorf("NZBKing username and password are required")
	}
	pageURL, err := url.Parse(engine.signinPage)
	if err != nil || pageURL.Scheme == "" || pageURL.Host == "" {
		return fmt.Errorf("invalid NZBKing sign-in page URL")
	}
	page, _, err := loadURL(engine.signinPage)
	if err != nil {
		return fmt.Errorf("load sign-in page: %w", err)
	}

	tokenizer := html.NewTokenizer(strings.NewReader(page))
	csrfToken := ""
findToken:
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			if err := tokenizer.Err(); err != io.EOF {
				return fmt.Errorf("read sign-in page: %w", err)
			}
			break findToken
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokenizer.Token()
			if token.Data != "input" {
				continue
			}
			var name, value string
			for _, attribute := range token.Attr {
				switch attribute.Key {
				case "name":
					name = attribute.Val
				case "value":
					value = attribute.Val
				}
			}
			if name == "csrfmiddlewaretoken" {
				csrfToken = value
				break findToken
			}
		}
	}
	if csrfToken == "" {
		return fmt.Errorf("could not find CSRF token in the sign-in page")
	}

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, field := range []struct{ name, value string }{
		{"csrfmiddlewaretoken", csrfToken},
		{"currenturl", ""},
		{"user", conf.Nzbking.Username},
		{"current-password", conf.Nzbking.Password},
	} {
		if err := form.WriteField(field.name, field.value); err != nil {
			return fmt.Errorf("build sign-in form: %w", err)
		}
	}
	if err := form.Close(); err != nil {
		return fmt.Errorf("build sign-in form: %w", err)
	}
	response, _, err := postURLWithHeaders(engine.signinURL, &body, form.FormDataContentType(), map[string]string{
		"Origin":           pageURL.Scheme + "://" + pageURL.Host,
		"Referer":          engine.signinPage,
		"X-Requested-With": "XMLHttpRequest",
	})
	if err != nil {
		return fmt.Errorf("sign-in request failed: %w", err)
	}
	var result struct {
		Status *int `json:"status"`
	}
	if err := json.Unmarshal(response, &result); err != nil {
		return fmt.Errorf("decode sign-in response: %w", err)
	}
	if result.Status == nil {
		return fmt.Errorf("sign-in response missing status")
	}
	if *result.Status == 3 {
		return fmt.Errorf("sign-in service unavailable; please try again later")
	}
	if *result.Status != 0 && *result.Status != 1 {
		return fmt.Errorf("sign-in failed; please check username and password")
	}
	signinURL, err := url.Parse(engine.signinURL)
	if err != nil {
		return fmt.Errorf("invalid NZBKing sign-in URL: %w", err)
	}
	for _, cookie := range defaultClient.Jar.Cookies(signinURL) {
		if cookie.Name == "__Host-nzbking" && cookie.Value != "" {
			return nil
		}
	}
	return fmt.Errorf("sign-in failed: authentication cookie not set")
}
