package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Tensai75/nzbparser"
	"golang.org/x/net/html"
)

const (
	nzbKingAuthCookie       = "__Host-nzbking"
	nzbKingAuthRequiredText = "a free account and sign-in are required"
	nzbKingMaxResponseSize  = 256 << 20
	nzbKingMaxSigninSize    = 1 << 20
	nzbKingHTTPTimeout      = 60 * time.Second
	nzbKingAuthBackoff      = time.Minute
	nzbKingMaxAuthBackoff   = 10 * time.Minute
)

var (
	errNZBKingServiceUnavailable = errors.New("sign-in service unavailable, try again later")
	errNZBKingInvalidCredentials = errors.New("sign-in failed, check username and password")
	errNZBKingMissingAuthCookie  = errors.New("sign-in failed, authentication cookie not set")

	nzbKingResultPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)href=["']/details:([^"'/]+)/?["']`),
		regexp.MustCompile(`(?i)href=["']/nzb:([^"'/]+)/?["']`),
	}
	nzbKingResultIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

type nzbKingSession struct {
	mu            sync.Mutex
	client        *http.Client
	backoffUntil  time.Time
	backoffReason string
}

var sharedNZBKingSession nzbKingSession

type nzbKingRateLimitError struct {
	retryAfter time.Duration
}

func (e *nzbKingRateLimitError) Error() string {
	return "too many sign-in attempts, try again later"
}

func newNZBKingClient() (*http.Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Jar:       jar,
		Timeout:   nzbKingHTTPTimeout,
		Transport: http.DefaultTransport.(*http.Transport).Clone(),
	}, nil
}

func resetNZBKingSession() {
	sharedNZBKingSession.mu.Lock()
	defer sharedNZBKingSession.mu.Unlock()
	if sharedNZBKingSession.client != nil {
		sharedNZBKingSession.client.CloseIdleConnections()
	}
	sharedNZBKingSession.client = nil
	sharedNZBKingSession.backoffUntil = time.Time{}
	sharedNZBKingSession.backoffReason = ""
}

func (s *nzbKingSession) invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != nil {
		s.client.CloseIdleConnections()
	}
	s.client = nil
	s.backoffUntil = time.Time{}
	s.backoffReason = ""
}

func (s *nzbKingSession) clientLocked() (*http.Client, error) {
	if s.client != nil {
		return s.client, nil
	}
	client, err := newNZBKingClient()
	if err != nil {
		return nil, err
	}
	s.client = client
	return client, nil
}

func (s *nzbKingSession) getClient() (*http.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clientLocked()
}

func (s *nzbKingSession) ensureAuthenticated(baseURL, username, password string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	client, err := s.clientLocked()
	if err != nil {
		return fmt.Errorf("error creating HTTP client: %w", err)
	}
	if hasNZBKingAuthCookie(client, baseURL) {
		return nil
	}
	if time.Now().Before(s.backoffUntil) {
		if s.backoffReason != "" {
			return fmt.Errorf("sign-in retry temporarily suspended after previous failure: %s", s.backoffReason)
		}
		return errors.New("sign-in retry temporarily suspended after a previous failure")
	}

	if err := signInNZBKing(client, baseURL, username, password); err != nil {
		var rateLimit *nzbKingRateLimitError
		if errors.As(err, &rateLimit) {
			backoff := rateLimit.retryAfter
			if backoff <= 0 {
				backoff = nzbKingAuthBackoff
			}
			if backoff > nzbKingMaxAuthBackoff {
				backoff = nzbKingMaxAuthBackoff
			}
			s.backoffUntil = time.Now().Add(backoff)
			s.backoffReason = err.Error()
		} else if errors.Is(err, errNZBKingInvalidCredentials) || errors.Is(err, errNZBKingServiceUnavailable) || errors.Is(err, errNZBKingMissingAuthCookie) {
			s.backoffUntil = time.Now().Add(nzbKingAuthBackoff)
			s.backoffReason = err.Error()
		}
		return err
	}
	s.backoffUntil = time.Time{}
	s.backoffReason = ""
	return nil
}

func signInNZBKing(client *http.Client, baseURL, username, password string) error {
	signinPageURL := baseURL + "/signin.html"
	signinAPIURL := baseURL + "/signin/"

	body, resp, err := nzbKingRequest(client, http.MethodGet, signinPageURL, nil, "", nil, nzbKingMaxSigninSize)
	if err != nil {
		return fmt.Errorf("error loading sign-in page: %w", err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return &nzbKingRateLimitError{retryAfter: parseNZBKingRetryAfter(resp.Header.Get("Retry-After"))}
	}
	if resp.StatusCode == http.StatusServiceUnavailable {
		return errNZBKingServiceUnavailable
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to load sign-in page (HTTP %d)", resp.StatusCode)
	}

	csrfToken, err := extractNZBKingCSRFToken(string(body))
	if err != nil {
		return err
	}
	formData, contentType, err := makeNZBKingSigninForm(csrfToken, username, password)
	if err != nil {
		return fmt.Errorf("error creating sign-in form: %w", err)
	}
	headers := map[string]string{
		"Origin":           baseURL,
		"Referer":          signinPageURL,
		"X-Requested-With": "XMLHttpRequest",
	}
	body, resp, err = nzbKingRequest(client, http.MethodPost, signinAPIURL, formData, contentType, headers, nzbKingMaxSigninSize)
	if err != nil {
		return fmt.Errorf("sign-in request failed: %w", err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return &nzbKingRateLimitError{retryAfter: parseNZBKingRetryAfter(resp.Header.Get("Retry-After"))}
	}
	if resp.StatusCode == http.StatusServiceUnavailable {
		return errNZBKingServiceUnavailable
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("sign-in request failed (HTTP %d)", resp.StatusCode)
	}

	var result struct {
		Status int `json:"status"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return errors.New("sign-in returned an invalid response")
	}
	switch result.Status {
	case 0, 1:
		// successful sign-in or already signed in
	case 3:
		return errNZBKingServiceUnavailable
	default:
		return errNZBKingInvalidCredentials
	}
	if !hasNZBKingAuthCookie(client, baseURL) {
		return errNZBKingMissingAuthCookie
	}
	return nil
}

func makeNZBKingSigninForm(csrfToken, username, password string) (*bytes.Buffer, string, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	fields := [][2]string{
		{"csrfmiddlewaretoken", csrfToken},
		{"currenturl", ""},
		{"user", username},
		{"current-password", password},
	}
	for _, field := range fields {
		if err := writer.WriteField(field[0], field[1]); err != nil {
			writer.Close()
			return nil, "", err
		}
	}
	contentType := writer.FormDataContentType()
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return body, contentType, nil
}

func extractNZBKingCSRFToken(body string) (string, error) {
	document, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("error parsing sign-in page: %w", err)
	}
	var token string
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if token != "" {
			return
		}
		if node.Type == html.ElementNode && node.Data == "input" {
			var name, value string
			for _, attr := range node.Attr {
				switch attr.Key {
				case "name":
					name = attr.Val
				case "value":
					value = attr.Val
				}
			}
			if name == "csrfmiddlewaretoken" && value != "" {
				token = value
				return
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)
	if token == "" {
		return "", errors.New("could not find CSRF token in the sign-in page")
	}
	return token, nil
}

func hasNZBKingAuthCookie(client *http.Client, baseURL string) bool {
	if client == nil || client.Jar == nil {
		return false
	}
	parsedURL, err := url.Parse(baseURL + "/")
	if err != nil {
		return false
	}
	for _, cookie := range client.Jar.Cookies(parsedURL) {
		if cookie.Name == nzbKingAuthCookie {
			return true
		}
	}
	return false
}

func parseNZBKingRetryAfter(value string) time.Duration {
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds < 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if retryTime, err := http.ParseTime(value); err == nil {
		return max(time.Until(retryTime), 0)
	}
	return 0
}

func nzbKingBaseURL(searchURL string) (string, error) {
	parsedURL, err := url.Parse(strings.Replace(searchURL, "%s", "", 1))
	if err != nil {
		return "", fmt.Errorf("invalid NZBKing search URL: %w", err)
	}
	if parsedURL.Scheme == "" || parsedURL.Host == "" {
		return "", errors.New("invalid NZBKing search URL")
	}
	return parsedURL.Scheme + "://" + parsedURL.Host, nil
}

func nzbKingRequest(client *http.Client, method, rawURL string, body io.Reader, contentType string, headers map[string]string, maxSize int64) ([]byte, *http.Response, error) {
	req, err := http.NewRequest(method, rawURL, body)
	if err != nil {
		return nil, nil, err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	responseBody, err := readNZBKingResponse(resp.Body, maxSize)
	if err != nil {
		return nil, resp, err
	}
	return responseBody, resp, nil
}

func readNZBKingResponse(body io.Reader, maxSize int64) ([]byte, error) {
	responseBody, err := io.ReadAll(io.LimitReader(body, maxSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(responseBody)) > maxSize {
		return nil, fmt.Errorf("response larger than %d bytes", maxSize)
	}
	return responseBody, nil
}

func isNZBKingAuthRequired(resp *http.Response, body []byte) bool {
	if resp != nil && resp.Request != nil && resp.Request.URL != nil {
		path := resp.Request.URL.Path
		if path == "/signin.html" || path == "/signin/" {
			return true
		}
	}
	probe := body
	if len(probe) > 256<<10 {
		probe = probe[:256<<10]
	}
	return bytes.Contains(bytes.ToLower(probe), []byte(nzbKingAuthRequiredText))
}

func getNZBKingAuthenticated(session *nzbKingSession, baseURL, rawURL, username, password string) ([]byte, error) {
	for range 2 {
		if err := session.ensureAuthenticated(baseURL, username, password); err != nil {
			return nil, err
		}
		client, err := session.getClient()
		if err != nil {
			return nil, fmt.Errorf("error creating HTTP client: %w", err)
		}
		body, resp, err := nzbKingRequest(client, http.MethodGet, rawURL, nil, "", nil, nzbKingMaxResponseSize)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || isNZBKingAuthRequired(resp, body) {
			session.invalidate()
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			return nil, errors.New("NZBKing rate limited the request, try again later")
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("NZBKing returned %s", resp.Status)
		}
		return body, nil
	}
	return nil, errors.New("NZBKing authentication expired or was not accepted")
}

func extractNZBKingResultID(body string) (string, error) {
	for _, pattern := range nzbKingResultPatterns {
		match := pattern.FindStringSubmatch(body)
		if match == nil {
			continue
		}
		id := match[1]
		if !nzbKingResultIDPattern.MatchString(id) {
			return "", errors.New("invalid characters in NZBKing result ID")
		}
		return id, nil
	}
	return "", errors.New("no results found")
}

// nzbkingSearch signs in with the configured free NZBKing account, reuses the
// authenticated session and downloads the first result.
func nzbkingSearch(engine SearchEngine, name string) error {
	username := strings.TrimSpace(conf.Nzbking.Username)
	password := conf.Nzbking.Password
	if username == "" || password == "" {
		return errors.New("NZBKing requires a free account, set username and password in [NZBKING]")
	}
	baseURL, err := nzbKingBaseURL(engine.searchURL)
	if err != nil {
		return err
	}

	searchString := engine.cleanSearchString(args.Header)
	searchURL := fmt.Sprintf(engine.searchURL, url.QueryEscape(searchString))
	body, err := getNZBKingAuthenticated(&sharedNZBKingSession, baseURL, searchURL, username, password)
	if err != nil {
		return fmt.Errorf("error calling search URL: %s", err.Error())
	}

	resultID, err := extractNZBKingResultID(string(body))
	if err != nil {
		return err
	}
	downloadURL := fmt.Sprintf(engine.downloadURL, url.PathEscape(resultID))
	body, err = getNZBKingAuthenticated(&sharedNZBKingSession, baseURL, downloadURL, username, password)
	if err != nil {
		return fmt.Errorf("error calling download URL: %s", err.Error())
	}

	nzb, err := nzbparser.ParseString(string(body))
	if err != nil {
		return fmt.Errorf("error parsing NZB file: %s", err.Error())
	}
	if nzb.Files.Len() == 0 {
		return errors.New("the returned NZB file is empty")
	}
	processResult(nzb, name)
	return nil
}
