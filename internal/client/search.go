package client

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/url"
	"strings"
)

// Search finds libraries by name: GET /api/v2/libs/search?libraryName=X&query=Y
// (OpenAPI 2.0.0). The server ranks the results for the question with an
// LLM; the order is kept. An empty slice is a valid "no matches" result.
//
// The spec marks both parameters required (minLength 1). An empty name is
// refused before any request. An empty question is replaced by the name,
// so the request always meets the spec.
func (c *Client) Search(ctx context.Context, libraryName, query string) ([]Library, error) {
	libraryName = strings.TrimSpace(libraryName)
	if libraryName == "" {
		return nil, fmt.Errorf("empty library name: %w", ErrBadRequest)
	}
	query = strings.TrimSpace(query)
	if query == "" {
		query = libraryName
	}
	q := url.Values{}
	q.Set("libraryName", libraryName)
	q.Set("query", query)
	_, body, err := c.do(ctx, "GET", "/api/v2/libs/search", q, "application/json")
	if err != nil {
		return nil, err
	}
	var sr searchResponse
	if err := json.Unmarshal(body, &sr); err != nil {
		return nil, fmt.Errorf("decode search response: %w", err)
	}
	return sr.Results, nil
}

// Verify is a cheap probe used by `c7search auth status`. Returns nil if the
// API answered (regardless of result count); returns an error wrapping
// ErrUnauthorized / ErrRateLimited / etc on failure.
func (c *Client) Verify(ctx context.Context) error {
	_, err := c.Search(ctx, "react", "")
	return err
}

// Usage returns this month's request count for the member who owns the
// API key: GET /api/v2/usage?days=1. The endpoint needs a key, and calls
// to it do not count as requests.
func (c *Client) Usage(ctx context.Context) (Usage, error) {
	q := url.Values{}
	q.Set("days", "1")
	_, body, err := c.do(ctx, "GET", "/api/v2/usage", q, "application/json")
	if err != nil {
		return Usage{}, err
	}
	var u Usage
	if err := json.Unmarshal(body, &u); err != nil {
		return Usage{}, fmt.Errorf("decode usage response: %w", err)
	}
	return u, nil
}
