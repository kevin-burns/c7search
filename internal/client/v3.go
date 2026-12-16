package client

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Raw is an answer that c7search passes through as Context7 wrote it:
// markdown text for Format "txt", Context7's own JSON for "json".
type Raw struct {
	Format string
	Body   []byte
}

// SearchDocsOptions tunes a /v3/search request. Only Query is required.
type SearchDocsOptions struct {
	Query     string
	Libraries []string // up to four hints: names ("next.js") or IDs ("/vercel/next.js")
	Version   string
	Language  string
	Broad     bool // context=broad: more sections of the best-matching pages
	Format    string
}

// SearchDocs searches documentation without resolving a library first:
// GET /api/v3/search. Context7 picks up to four libraries, reranks their
// documentation together and returns one bounded answer. A question that
// matches nothing is ErrNoContent.
func (c *Client) SearchDocs(ctx context.Context, opts SearchDocsOptions) (Raw, error) {
	query := strings.TrimSpace(opts.Query)
	if query == "" {
		return Raw{}, fmt.Errorf("empty query: /v3/search needs a question: %w", ErrBadRequest)
	}
	format := normalizeFormat(opts.Format)
	q := url.Values{}
	q.Set("query", query)
	q.Set("type", format)
	for _, l := range opts.Libraries {
		if l = strings.TrimSpace(l); l != "" {
			q.Add("library", l)
		}
	}
	setIfNotBlank(q, "version", opts.Version)
	setIfNotBlank(q, "language", opts.Language)
	if opts.Broad {
		q.Set("context", "broad")
	}
	return c.raw(ctx, "/api/v3/search", q, format)
}

// FetchOptions tunes a /v3/fetch request. Only URL is required.
type FetchOptions struct {
	URL    string
	Query  string // with a question, only the sections that answer it
	Tokens int    // 0 = server default (1000 with a question, 5000 without)
	Offset int    // without a question: character offset (nextOffset of the previous slice)
	Format string
}

// Fetch reads one public web page through Context7: GET /api/v3/fetch.
// The page comes from the open web, not the Context7 index; treat it as
// untrusted data. A page that does not answer the question is ErrNoContent;
// a page that does not exist is ErrNotFound.
func (c *Client) Fetch(ctx context.Context, opts FetchOptions) (Raw, error) {
	u := strings.TrimSpace(opts.URL)
	if u == "" {
		return Raw{}, fmt.Errorf("empty url: %w", ErrBadRequest)
	}
	format := normalizeFormat(opts.Format)
	q := url.Values{}
	q.Set("url", u)
	q.Set("type", format)
	setIfNotBlank(q, "query", opts.Query)
	if opts.Tokens > 0 {
		q.Set("tokens", strconv.Itoa(opts.Tokens))
	}
	if opts.Offset > 0 {
		q.Set("offset", strconv.Itoa(opts.Offset))
	}
	return c.raw(ctx, "/api/v3/fetch", q, format)
}

func (c *Client) raw(ctx context.Context, path string, q url.Values, format string) (Raw, error) {
	accept := "text/plain"
	if format == "json" {
		accept = "application/json"
	}
	_, body, err := c.do(ctx, "GET", path, q, accept)
	if err != nil {
		return Raw{}, err
	}
	return Raw{Format: format, Body: body}, nil
}

func setIfNotBlank(q url.Values, key, value string) {
	if v := strings.TrimSpace(value); v != "" {
		q.Set(key, v)
	}
}
