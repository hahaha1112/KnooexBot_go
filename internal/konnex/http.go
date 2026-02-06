package konnex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

type Session struct {
	Client  *http.Client
	Jar     http.CookieJar
	Proxy   string
	Timeout time.Duration
}

func NewSession(proxyURL, referralCode string, timeout time.Duration) (*Session, error) {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}

	transport, err := NewTransport(proxyURL)
	if err != nil {
		return nil, err
	}

	client := &http.Client{
		Transport: transport,
		Jar:       jar,
		Timeout:   timeout,
	}

	hubURL, _ := url.Parse("https://hub.konnex.world/")
	jar.SetCookies(hubURL, []*http.Cookie{
		{
			Name:   "referral_code",
			Value:  referralCode,
			Path:   "/",
			Domain: "hub.konnex.world",
		},
	})

	return &Session{
		Client:  client,
		Jar:     jar,
		Proxy:   proxyURL,
		Timeout: timeout,
	}, nil
}

func DoJSON[T any](ctx context.Context, client *http.Client, req *http.Request) (T, int, []byte, error) {
	var zero T
	req = req.WithContext(ctx)
	resp, err := client.Do(req)
	if err != nil {
		return zero, 0, nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return zero, resp.StatusCode, nil, err
	}

	if resp.StatusCode >= 400 {
		return zero, resp.StatusCode, body, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	if len(body) == 0 {
		return zero, resp.StatusCode, body, nil
	}
	if err := json.Unmarshal(body, &zero); err != nil {
		return zero, resp.StatusCode, body, err
	}
	return zero, resp.StatusCode, body, nil
}

func DoNoBody(ctx context.Context, client *http.Client, req *http.Request) (int, []byte, error) {
	req = req.WithContext(ctx)
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if resp.StatusCode >= 400 {
		return resp.StatusCode, body, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return resp.StatusCode, body, nil
}

func NewGET(url string, headers http.Header) (*http.Request, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	copyHeaders(req.Header, headers)
	return req, nil
}

func NewPOSTJSON(url string, headers http.Header, payload any) (*http.Request, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	copyHeaders(req.Header, headers)
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func NewPOSTForm(url string, headers http.Header, values url.Values) (*http.Request, error) {
	encoded := values.Encode()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(encoded))
	if err != nil {
		return nil, err
	}
	copyHeaders(req.Header, headers)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req, nil
}

func copyHeaders(dst, src http.Header) {
	for k, vv := range src {
		for _, v := range vv {
			dst.Add(k, v)
		}
	}
}

var errUnsupportedProxy = errors.New("unsupported proxy scheme")
