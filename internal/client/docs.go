package client

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/url"
	"strings"
)

// DocsV2 fetches documentation via the v2 unified context endpoint:
// GET /api/v2/context?libraryId=X&query=Y&type=txt|json. The libraryId
// goes in the querystring (not the URL path) and `Topic` becomes the
// semantic `query` parameter, which the endpoint requires. This matches the public skill at
// github.com/intellectronica/agent-skills/skills/context7 and the path
// the upstream MCP server speaks.
//
// Library IDs are passed through as-is (leading slash preserved if
// present). The endpoint accepts both "/vercel/next.js" and "vercel/next.js".
func (c *Client) DocsV2(ctx context.Context, id string, opts DocsOptions) (Doc, error) {
	libraryID := strings.TrimSpace(id)
	if libraryID == "" {
		return Doc{}, fmt.Errorf("empty library id: %w", ErrBadRequest)
	}
	if !strings.HasPrefix(libraryID, "/") {
		libraryID = "/" + libraryID
	}
	// The endpoint requires `query` (OpenAPI 2.0.0): without it the API
	// answers 400 "expected string, received undefined".
	topic := strings.TrimSpace(opts.Topic)
	if topic == "" {
		return Doc{}, fmt.Errorf("empty query: /v2/context needs a question: %w", ErrBadRequest)
	}
	format := normalizeFormat(opts.Format)

	// No `tokens`: /v2/context has no token budget.
	q := url.Values{}
	q.Set("libraryId", libraryID)
	q.Set("type", format)
	q.Set("query", topic)
	if v := strings.TrimSpace(opts.Version); v != "" {
		q.Set("version", v)
	}
	if l := strings.TrimSpace(opts.Language); l != "" {
		q.Set("language", l)
	}

	accept := "text/plain"
	if format == "json" {
		accept = "application/json"
	}

	_, body, err := c.do(ctx, "GET", "/api/v2/context", q, accept)
	if err != nil {
		return Doc{}, err
	}

	doc := Doc{LibraryID: libraryID, Format: format}
	if format == "json" {
		var dr docsJSONResponse
		if err := json.Unmarshal(body, &dr); err != nil {
			return Doc{}, fmt.Errorf("decode docs v2 response: %w", err)
		}
		doc.Snippets = dr.Snippets
		doc.Version = dr.Version
		// The served ID differs from the requested one when the library
		// moved (the API follows up to three moves) or a version was named.
		if dr.LibraryID != "" {
			doc.LibraryID = dr.LibraryID
		}
	} else {
		doc.Body = string(body)
	}
	return doc, nil
}

// NormalizeLibraryID accepts "/owner/repo", "owner/repo", or " owner/repo "
// and returns the canonical "owner/repo" form: no surrounding whitespace,
// no leading slashes (any number — typo'd "//owner/repo" or even mixed
// slash/space prefixes get cleaned). The Context7 API is case-insensitive
// on lookup, so we preserve user casing.
func NormalizeLibraryID(id string) string {
	// Iterate strip-whitespace then strip-leading-slashes until the
	// result is stable. Uses unicode.IsSpace via TrimSpace so it covers
	// every whitespace codepoint (\f, \v, NBSP, etc.) rather than a
	// hand-rolled cutset.
	prev := ""
	for id != prev {
		prev = id
		id = strings.TrimSpace(id)
		id = strings.TrimLeft(id, "/")
	}
	return id
}

func normalizeFormat(f string) string {
	switch strings.ToLower(strings.TrimSpace(f)) {
	case "json":
		return "json"
	case "", "txt", "text", "md", "markdown":
		return "txt"
	default:
		return "txt"
	}
}
