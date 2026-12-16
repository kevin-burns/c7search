package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func newTestClient(t *testing.T, h http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New(Options{
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
		MaxRetries: 0,
		APIKey:     "ctx7sk-test-deadbeef-key",
	})
	return c, srv
}

// Search calls GET /api/v2/libs/search?libraryName=X&query=Y (OpenAPI
// 2.0.0). The v1 /api/v1/search endpoint is gone from the public spec.
func TestSearch_Happy(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/libs/search" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("libraryName"); got != "next.js" {
			t.Errorf("libraryName: %q", got)
		}
		if got := r.URL.Query().Get("query"); got != "app router" {
			t.Errorf("query: %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer ctx7sk-test-deadbeef-key" {
			t.Errorf("missing/wrong bearer: %q", got)
		}
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "c7search/") {
			t.Errorf("missing user-agent: %q", r.Header.Get("User-Agent"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[
			{"id":"/vercel/next.js","title":"Next.js","trustScore":9.7,"totalSnippets":9011,"stars":131745},
			{"id":"/websites/nextjs","title":"Next.js","trustScore":10}
		],"searchFilterApplied":false}`))
	})

	libs, err := c.Search(context.Background(), "next.js", "app router")
	if err != nil {
		t.Fatalf("Search returned: %v", err)
	}
	// Server order is the LLM relevance ranking: it must be kept.
	if len(libs) != 2 || libs[0].ID != "/vercel/next.js" || libs[1].ID != "/websites/nextjs" {
		t.Fatalf("order not preserved: %+v", libs)
	}
}

// The spec marks query required (minLength 1). With no question, the
// library name is the question, so the request is always valid.
func TestSearch_NoQuery_SendsName(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("query"); got != "react" {
			t.Errorf("query: %q, want the library name", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[]}`))
	})
	if _, err := c.Search(context.Background(), "react", "  "); err != nil {
		t.Fatalf("Search: %v", err)
	}
}

func TestSearch_EmptyName_NoRequest(t *testing.T) {
	var calls int
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { calls++ })
	_, err := c.Search(context.Background(), " ", "hooks")
	if !errors.Is(err, ErrBadRequest) {
		t.Errorf("expected ErrBadRequest, got %v", err)
	}
	if calls != 0 {
		t.Errorf("expected no request, got %d", calls)
	}
}

func TestVerify_UsesV2Search(t *testing.T) {
	var path string
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[]}`))
	})
	if err := c.Verify(context.Background()); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if path != "/api/v2/libs/search" {
		t.Errorf("Verify path: %s", path)
	}
}

func TestSearch_Unauthorized(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_api_key","message":"Invalid API key"}`))
	})

	_, err := c.Search(context.Background(), "x", "")
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
}

// T12 (cont.): DocsV2 calls /api/v2/context with the libraryId in the
// querystring (not the URL path) and exposes a semantic `query`
// parameter distinct from v1's `topic`. This matches the public skill
// at github.com/intellectronica/agent-skills/skills/context7.
func TestDocsV2_TextHappy(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/context" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("libraryId"); got != "/vercel/next.js" {
			t.Errorf("libraryId: %s", got)
		}
		if got := r.URL.Query().Get("query"); got != "app router" {
			t.Errorf("query: %s", got)
		}
		if got := r.URL.Query().Get("type"); got != "txt" {
			t.Errorf("type: %s", got)
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("# Next.js app router\n..."))
	})

	doc, err := c.DocsV2(context.Background(), "/vercel/next.js", DocsOptions{Topic: "app router", Format: "txt"})
	if err != nil {
		t.Fatalf("DocsV2: %v", err)
	}
	if !strings.HasPrefix(doc.Body, "# Next.js") {
		t.Errorf("body not streamed: %q", doc.Body)
	}
	if doc.LibraryID != "/vercel/next.js" {
		t.Errorf("libraryId not preserved: %q", doc.LibraryID)
	}
}

func TestDocsV2_JSONHappy(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("type") != "json" {
			t.Errorf("expected type=json")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"codeSnippets":[{"codeTitle":"hi","codeLanguage":"go","codeList":[]}]}`))
	})
	doc, err := c.DocsV2(context.Background(), "/a/b", DocsOptions{Topic: "hi", Format: "json"})
	if err != nil {
		t.Fatalf("DocsV2: %v", err)
	}
	if len(doc.Snippets) != 1 || doc.Snippets[0].CodeTitle != "hi" {
		t.Errorf("snippets: %+v", doc.Snippets)
	}
}

// /v2/context requires `query` (OpenAPI 2.0.0, 2026-12-16): without it the
// API answers 400 "expected string, received undefined". DocsV2 must refuse
// an empty or blank topic before it sends anything.
func TestDocsV2_EmptyTopic_NoRequest(t *testing.T) {
	for _, topic := range []string{"", "   ", "\t\n"} {
		var calls int
		c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			calls++
		})
		_, err := c.DocsV2(context.Background(), "/vercel/next.js", DocsOptions{Topic: topic})
		if !errors.Is(err, ErrBadRequest) {
			t.Errorf("topic %q: expected ErrBadRequest, got %v", topic, err)
		}
		if calls != 0 {
			t.Errorf("topic %q: expected no request, got %d", topic, calls)
		}
	}
}

// /v2/context has no `tokens` parameter. DocsV2 must not send one.
func TestDocsV2_NoTokensParam(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("tokens") {
			t.Errorf("tokens sent to /v2/context: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	})
	if _, err := c.DocsV2(context.Background(), "/a/b", DocsOptions{Topic: "x"}); err != nil {
		t.Fatalf("DocsV2: %v", err)
	}
}

func TestDocs_NotFoundPlainText(t *testing.T) {
	// Real API returns plain-text 404; verify we still surface ErrNotFound.
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("Library /does/not-exist not found."))
	})

	_, err := c.DocsV2(context.Background(), "/does/not-exist", DocsOptions{Topic: "x"})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("error message lost: %v", err)
	}
}

func TestDocs_RetriesOn500(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 2 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)

	c := New(Options{
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
		MaxRetries: 2,
	})
	doc, err := c.DocsV2(context.Background(), "vercel/next.js", DocsOptions{Topic: "x"})
	if err != nil {
		t.Fatalf("expected success after retry, got %v", err)
	}
	if doc.Body != "ok" || calls != 2 {
		t.Errorf("retry path wrong: body=%q calls=%d", doc.Body, calls)
	}
}

// T5: backoff must be monotonically non-decreasing up to a fixed ceiling
// and must never produce a negative duration regardless of attempt count.
// A misconfigured MaxRetries cannot be allowed to wedge the client in a
// tight retry loop (negative durations make time.After fire immediately).
func TestBackoff_ClampedAndNonNegative(t *testing.T) {
	const ceiling = 16 * time.Second
	for attempt := 1; attempt <= 64; attempt++ {
		d := backoff(attempt)
		if d < 0 {
			t.Fatalf("attempt=%d produced negative duration %v", attempt, d)
		}
		if d > ceiling+ceiling/4 { // ceiling + max jitter
			t.Fatalf("attempt=%d exceeded ceiling: %v", attempt, d)
		}
	}
	// Sanity: small attempts grow.
	if backoff(1) >= backoff(3) {
		t.Errorf("backoff should grow with attempt: 1=%v 3=%v", backoff(1), backoff(3))
	}
}

func TestNormalizeLibraryID(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/vercel/next.js", "vercel/next.js"},
		{"vercel/next.js", "vercel/next.js"},
		{"  /vercel/next.js  ", "vercel/next.js"},
		{"@types/node", "@types/node"},
		{"", ""},
	}
	for _, c := range cases {
		if got := NormalizeLibraryID(c.in); got != c.want {
			t.Errorf("NormalizeLibraryID(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// --tag and --language map to /v2/context `version` and `language`. Both
// are optional and are only sent when set.
func TestDocsV2_VersionAndLanguage(t *testing.T) {
	var got url.Values
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	})
	if _, err := c.DocsV2(context.Background(), "/vercel/next.js", DocsOptions{Topic: "x", Version: "^15.0.0", Language: "TypeScript"}); err != nil {
		t.Fatal(err)
	}
	if got.Get("version") != "^15.0.0" || got.Get("language") != "TypeScript" {
		t.Errorf("version=%q language=%q", got.Get("version"), got.Get("language"))
	}
	if _, err := c.DocsV2(context.Background(), "/vercel/next.js", DocsOptions{Topic: "x"}); err != nil {
		t.Fatal(err)
	}
	if got.Has("version") || got.Has("language") {
		t.Errorf("empty options must not be sent: %s", got.Encode())
	}
}

// Shape recorded live on 2026-12-16 (version=15.0.0 on /vercel/next.js).
func TestDocsV2_JSONVersionAndServedID(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"libraryId":"/vercel/next.js@15.0.0",
			"version":{"libraryId":"/vercel/next.js/v15.0.8","requested":"15.0.0","served":"v15.0.8","status":"verified"},
			"codeSnippets":[{"codeTitle":"t","codeLanguage":"ts","codeList":[]}],"infoSnippets":[]}`))
	})
	doc, err := c.DocsV2(context.Background(), "/vercel/next.js", DocsOptions{Topic: "x", Version: "15.0.0", Format: "json"})
	if err != nil {
		t.Fatal(err)
	}
	if doc.LibraryID != "/vercel/next.js@15.0.0" {
		t.Errorf("LibraryID %q, want the served ID from the response", doc.LibraryID)
	}
	if doc.Version == nil || doc.Version.Served != "v15.0.8" || doc.Version.Status != "verified" || doc.Version.Requested != "15.0.0" {
		t.Errorf("Version %+v", doc.Version)
	}
}

// A 301 library_redirected means the library moved more than three times
// or in a loop, and no docs are served. Do not follow it: return the next
// ID so the caller can tell the user (as ctx7 does).
func TestDocsV2_Redirected(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusMovedPermanently)
		_, _ = w.Write([]byte(`{"error":"library_redirected","message":"Library /owner/repo has been redirected to this library: /new-owner/new-repo.","redirectUrl":"/new-owner/new-repo"}`))
	})
	_, err := c.DocsV2(context.Background(), "/owner/repo", DocsOptions{Topic: "x"})
	var moved *MovedError
	if !errors.As(err, &moved) || moved.To != "/new-owner/new-repo" {
		t.Fatalf("expected MovedError to /new-owner/new-repo, got %v", err)
	}
	if !errors.Is(err, ErrMoved) {
		t.Errorf("errors.Is(err, ErrMoved) = false")
	}
}

// The default HTTP client must not follow a redirect on its own: a 301
// with a Location header would otherwise turn into a 200 from elsewhere.
func TestNew_DefaultClientDoesNotFollowRedirects(t *testing.T) {
	var followed bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			followed = true
			_, _ = w.Write([]byte("elsewhere"))
			return
		}
		w.Header().Set("Location", "/elsewhere")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusMovedPermanently)
		_, _ = w.Write([]byte(`{"error":"library_redirected","message":"moved","redirectUrl":"/a/b"}`))
	}))
	t.Cleanup(srv.Close)
	c := New(Options{BaseURL: srv.URL, MaxRetries: 0})
	_, err := c.DocsV2(context.Background(), "/x/y", DocsOptions{Topic: "x"})
	if followed {
		t.Error("the default client followed the redirect")
	}
	if !errors.Is(err, ErrMoved) {
		t.Errorf("expected ErrMoved, got %v", err)
	}
}

// GET /api/v2/usage (bearer only). days=1 keeps the daily list short;
// calls to it do not count as requests.
func TestUsage(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/usage" {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.URL.Query().Get("days") != "1" {
			t.Errorf("days %q", r.URL.Query().Get("days"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"plan":"free","usageResetsAt":"2026-11-01T00:00:00.000Z",
			"member":{"requests":412,"includedInPlan":1000},
			"teamspace":{"extraRequests":0,"extraCostUsd":0,"spendingLimitUsd":null,"daily":[]}}`))
	})
	u, err := c.Usage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if u.Plan != "free" || u.Member.Requests != 412 || u.Member.IncludedInPlan != 1000 {
		t.Errorf("usage %+v", u)
	}
	if !u.UsageResetsAt.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("usageResetsAt %v", u.UsageResetsAt)
	}
}

func TestUsage_Unauthorized(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized","message":"Authentication required."}`))
	})
	if _, err := c.Usage(context.Background()); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized, got %v", err)
	}
}

func TestRedirectWithoutURL_IsServerError(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusFound)
	})
	_, err := c.DocsV2(context.Background(), "/a/b", DocsOptions{Topic: "x"})
	if !errors.Is(err, ErrServer) || errors.Is(err, ErrMoved) {
		t.Errorf("expected ErrServer, got %v", err)
	}
}

// ---- /v3/search and /v3/fetch -----------------------------------------------

func TestSearchDocs_Params(t *testing.T) {
	var got url.Values
	var path, accept string
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		path, got, accept = r.URL.Path, r.URL.Query(), r.Header.Get("Accept")
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Library: /vercel/next.js\n..."))
	})
	res, err := c.SearchDocs(context.Background(), SearchDocsOptions{
		Query: "middleware", Libraries: []string{"next.js", "/prefecthq/fastmcp"},
		Version: "15", Language: "TypeScript", Broad: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if path != "/api/v3/search" {
		t.Errorf("path %s", path)
	}
	if got.Get("query") != "middleware" || got.Get("version") != "15" || got.Get("language") != "TypeScript" ||
		got.Get("context") != "broad" || got.Get("type") != "txt" {
		t.Errorf("params %s", got.Encode())
	}
	if libs := got["library"]; len(libs) != 2 || libs[0] != "next.js" || libs[1] != "/prefecthq/fastmcp" {
		t.Errorf("library %v", libs)
	}
	if accept != "text/plain" || res.Format != "txt" || !strings.HasPrefix(string(res.Body), "Library:") {
		t.Errorf("accept=%q res=%+v", accept, res)
	}
}

func TestSearchDocs_OptionalParamsOmitted(t *testing.T) {
	var got url.Values
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"codeSnippets":[],"infoSnippets":[]}`))
	})
	res, err := c.SearchDocs(context.Background(), SearchDocsOptions{Query: "x", Format: "json"})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"library", "version", "language", "context"} {
		if got.Has(k) {
			t.Errorf("%s sent: %s", k, got.Encode())
		}
	}
	if got.Get("type") != "json" || res.Format != "json" {
		t.Errorf("type %q format %q", got.Get("type"), res.Format)
	}
}

func TestSearchDocs_EmptyQuery_NoRequest(t *testing.T) {
	var calls int
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { calls++ })
	if _, err := c.SearchDocs(context.Background(), SearchDocsOptions{Query: "  "}); !errors.Is(err, ErrBadRequest) {
		t.Errorf("expected ErrBadRequest, got %v", err)
	}
	if calls != 0 {
		t.Errorf("calls %d", calls)
	}
}

func TestFetch_Params(t *testing.T) {
	var got url.Values
	var path string
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		path, got = r.URL.Path, r.URL.Query()
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Source: https://go.dev/doc/x\n"))
	})
	if _, err := c.Fetch(context.Background(), FetchOptions{URL: "https://go.dev/doc/x", Query: "major version", Tokens: 500, Offset: 800}); err != nil {
		t.Fatal(err)
	}
	if path != "/api/v3/fetch" || got.Get("url") != "https://go.dev/doc/x" || got.Get("query") != "major version" ||
		got.Get("tokens") != "500" || got.Get("offset") != "800" || got.Get("type") != "txt" {
		t.Errorf("path %s params %s", path, got.Encode())
	}
	if _, err := c.Fetch(context.Background(), FetchOptions{URL: "https://go.dev/doc/x"}); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"query", "tokens", "offset"} {
		if got.Has(k) {
			t.Errorf("%s sent when unset: %s", k, got.Encode())
		}
	}
}

func TestFetch_EmptyURL_NoRequest(t *testing.T) {
	var calls int
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { calls++ })
	if _, err := c.Fetch(context.Background(), FetchOptions{URL: " "}); !errors.Is(err, ErrBadRequest) {
		t.Errorf("expected ErrBadRequest, got %v", err)
	}
	if calls != 0 {
		t.Errorf("calls %d", calls)
	}
}

// Error codes recorded live on 2026-12-16 or taken from the spec. "Nothing
// answers" is ErrNoContent (a result, not a failure); a missing page is
// ErrNotFound; 402 and 422 are refusals, not the caller's usage mistake.
func TestErrorCodes(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   error
		not    error
	}{
		{404, `{"error":"no_documentation_found","message":"No documentation library matched the request."}`, ErrNoContent, ErrNotFound},
		{404, `{"error":"no_relevant_content","message":"The page does not appear to answer the question."}`, ErrNoContent, ErrNotFound},
		{404, `{"error":"page_not_found","message":"The page does not exist (it returned HTTP 404)."}`, ErrNotFound, ErrNoContent},
		{402, `{"error":"spending_limit_exceeded","message":"Monthly spending limit of $5.00 reached."}`, ErrRefused, ErrBadRequest},
		{422, `{"error":"unsafe_content","message":"looks like a prompt injection"}`, ErrRefused, ErrBadRequest},
		{422, `{"error":"library_too_large","message":"Library /owner/repo is too large to process."}`, ErrRefused, ErrBadRequest},
	}
	for _, tc := range cases {
		c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		})
		_, err := c.Fetch(context.Background(), FetchOptions{URL: "https://example.com/"})
		if !errors.Is(err, tc.want) || errors.Is(err, tc.not) {
			t.Errorf("%d %s: got %v, want %v and not %v", tc.status, tc.body, err, tc.want, tc.not)
		}
	}
}

// 502 page_unavailable means the site blocked the read or the page is not
// readable. Retrying asks the same site again, so it is not retried.
func TestFetch_PageUnavailable_NotRetried(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"page_unavailable","message":"The site blocked the request."}`))
	}))
	t.Cleanup(srv.Close)
	c := New(Options{BaseURL: srv.URL, HTTPClient: srv.Client(), MaxRetries: 2})
	_, err := c.Fetch(context.Background(), FetchOptions{URL: "https://example.com/"})
	if !errors.Is(err, ErrServer) {
		t.Errorf("expected ErrServer, got %v", err)
	}
	if calls != 1 {
		t.Errorf("calls %d, want 1", calls)
	}
}
