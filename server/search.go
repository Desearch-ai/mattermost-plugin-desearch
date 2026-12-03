package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"time"
)

const (
	searchURL        = "https://api.desearch.ai/search"
	searchTimeout    = 7 * time.Second
	maxResponseBytes = 256 * 1024
)

var searchClient = &http.Client{
	Timeout: searchTimeout,
	Transport: &http.Transport{
		ForceAttemptHTTP2: true,
		// Use the server's trust store and connect directly to the fixed API host.
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		IdleConnTimeout: 30 * time.Second,
		MaxIdleConns:    4,
	},
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type searchRequest struct {
	Query      string `json:"query"`
	Mode       string `json:"mode"`
	Count      int    `json:"count"`
	Highlights bool   `json:"highlights"`
	PageText   bool   `json:"page_text"`
	Summary    bool   `json:"summary"`
}

type searchResult struct {
	URL        string   `json:"url"`
	Title      string   `json:"title"`
	Highlights []string `json:"highlights"`
}

var (
	errUnauthorized = errors.New("search API rejected credential")
	errCredits      = errors.New("search credits unavailable")
	errThrottled    = errors.New("search API throttled request")
	errTimeout      = errors.New("search request timed out")
	errMalformed    = errors.New("invalid search response")
	errUnavailable  = errors.New("search API unavailable")
)

func search(key, query string) ([]searchResult, error) {
	body, err := json.Marshal(searchRequest{Query: query, Mode: "fast", Count: 10, Highlights: true})
	if err != nil {
		return nil, errUnavailable
	}
	req, err := http.NewRequest(http.MethodPost, searchURL, bytes.NewReader(body))
	if err != nil {
		return nil, errUnavailable
	}
	req.Header.Set("Authorization", key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := searchClient.Do(req)
	if err != nil {
		if os.IsTimeout(err) {
			return nil, errTimeout
		}
		return nil, errUnavailable
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errUnauthorized
	case http.StatusPaymentRequired:
		return nil, errCredits
	case http.StatusTooManyRequests:
		return nil, errThrottled
	default:
		return nil, errUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if os.IsTimeout(err) {
		return nil, errTimeout
	}
	if err != nil || len(raw) > maxResponseBytes {
		return nil, errMalformed
	}
	var envelope struct {
		Results []searchResult `json:"results"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Results == nil {
		return nil, errMalformed
	}
	return envelope.Results, nil
}
