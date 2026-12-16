package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/kevin-burns/c7search/internal/cache"
)

// ---- search ------------------------------------------------------------------

func TestSearch_Params(t *testing.T) {
	f := newFakeAPI(t)
	var got map[string][]string
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/search" {
			t.Errorf("path %s", r.URL.Path)
		}
		got = r.URL.Query()
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Library: /vercel/next.js\n### Middleware"))
	})
	var stdout, stderr bytes.Buffer
	exit := run(&stdout, &stderr, []string{"--no-cache", "search", "how", "do", "I", "add", "middleware",
		"--library", "next.js", "--library", "/vercel/next.js", "--tag", "15", "--language", "TypeScript", "--broad"})
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if q := got["query"]; len(q) != 1 || q[0] != "how do I add middleware" {
		t.Errorf("query %v", q)
	}
	if l := got["library"]; len(l) != 2 {
		t.Errorf("library %v", l)
	}
	if got["version"][0] != "15" || got["language"][0] != "TypeScript" || got["context"][0] != "broad" {
		t.Errorf("params %v", got)
	}
	if !strings.HasPrefix(stdout.String(), "Library: /vercel/next.js") {
		t.Errorf("stdout %q", stdout.String())
	}
}

// --json passes Context7's JSON through: c7search does not own that shape.
func TestSearch_JSONPassThrough(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("type") != "json" {
			t.Errorf("type %q", r.URL.Query().Get("type"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"codeSnippets":[{"libraryId":"/a/b","codeTitle":"t"}],"infoSnippets":[]}`))
	})
	var stdout bytes.Buffer
	if exit := run(&stdout, &bytes.Buffer{}, []string{"--no-cache", "--json", "search", "x"}); exit != 0 {
		t.Fatalf("exit %d", exit)
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, stdout.String())
	}
	if _, ok := got["codeSnippets"]; !ok {
		t.Errorf("codeSnippets missing: %v", got)
	}
}

func TestSearch_NoMatch_ExitOne(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"no_documentation_found","message":"No documentation library matched the request."}`))
	})
	if exit := run(&bytes.Buffer{}, &bytes.Buffer{}, []string{"--no-cache", "search", "zzqxv"}); exit != ExitNoResults {
		t.Errorf("exit %d, want %d", exit, ExitNoResults)
	}
}

func TestSearch_NoQuery_Usage(t *testing.T) {
	f := newFakeAPI(t)
	var calls int
	f.handle(func(w http.ResponseWriter, r *http.Request) { calls++ })
	for _, args := range [][]string{{"search"}, {"search", "  "}} {
		if exit := run(&bytes.Buffer{}, &bytes.Buffer{}, args); exit != ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, exit, ExitUsage)
		}
	}
	if calls != 0 {
		t.Errorf("calls %d", calls)
	}
}

// ---- fetch -------------------------------------------------------------------

func TestFetch_Params(t *testing.T) {
	f := newFakeAPI(t)
	var got map[string][]string
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/fetch" {
			t.Errorf("path %s", r.URL.Path)
		}
		got = r.URL.Query()
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Source: https://go.dev/doc/modules/version-numbers\n"))
	})
	var stdout, stderr bytes.Buffer
	exit := run(&stdout, &stderr, []string{"--no-cache", "fetch", "https://go.dev/doc/modules/version-numbers",
		"major", "version", "suffix", "--tokens", "500"})
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if got["url"][0] != "https://go.dev/doc/modules/version-numbers" || got["query"][0] != "major version suffix" || got["tokens"][0] != "500" {
		t.Errorf("params %v", got)
	}
	if strings.Contains(stderr.String(), "warning") {
		t.Errorf("fetch --tokens is a real option and must not warn: %q", stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "Source: ") {
		t.Errorf("stdout %q", stdout.String())
	}
}

func TestFetch_Offset(t *testing.T) {
	f := newFakeAPI(t)
	var got map[string][]string
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	})
	if exit := run(&bytes.Buffer{}, &bytes.Buffer{}, []string{"--no-cache", "fetch", "https://go.dev/x", "--offset", "800"}); exit != 0 {
		t.Fatalf("exit %d", exit)
	}
	if got["offset"][0] != "800" {
		t.Errorf("offset %v", got["offset"])
	}
	if _, ok := got["query"]; ok {
		t.Errorf("query sent without a question: %v", got)
	}
}

func TestFetch_NoRelevantContent_ExitOne(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"no_relevant_content","message":"The page does not appear to answer the question. Try another page, or search the documentation."}`))
	})
	var stderr bytes.Buffer
	if exit := run(&bytes.Buffer{}, &stderr, []string{"--no-cache", "fetch", "https://go.dev/x", "sourdough"}); exit != ExitNoResults {
		t.Errorf("exit %d, want %d", exit, ExitNoResults)
	}
	if !strings.Contains(stderr.String(), "does not appear to answer") {
		t.Errorf("stderr should carry the API message: %q", stderr.String())
	}
}

func TestFetch_NoURL_Usage(t *testing.T) {
	f := newFakeAPI(t)
	var calls int
	f.handle(func(w http.ResponseWriter, r *http.Request) { calls++ })
	if exit := run(&bytes.Buffer{}, &bytes.Buffer{}, []string{"fetch"}); exit != ExitUsage {
		t.Errorf("exit %d", exit)
	}
	if calls != 0 {
		t.Errorf("calls %d", calls)
	}
}

// ---- base URL ----------------------------------------------------------------

// These tests use the real newAPIClient, so the base URL resolution under
// test is the one users get.
func baseURLServer(t *testing.T, hits *int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestBaseURL_EnvAndFlag(t *testing.T) {
	var envHits, flagHits int
	envSrv := baseURLServer(t, &envHits)
	flagSrv := baseURLServer(t, &flagHits)

	t.Setenv("CONTEXT7_BASE_URL", envSrv.URL+"/")
	if exit := run(&bytes.Buffer{}, &bytes.Buffer{}, []string{"--no-cache", "docs", "/a/b", "x"}); exit != 0 {
		t.Fatalf("env: exit %d", exit)
	}
	if exit := run(&bytes.Buffer{}, &bytes.Buffer{}, []string{"--no-cache", "--base-url", flagSrv.URL, "docs", "/a/b", "x"}); exit != 0 {
		t.Fatalf("flag: exit %d", exit)
	}
	if envHits != 1 || flagHits != 1 {
		t.Errorf("envHits=%d flagHits=%d, want 1 and 1 (the flag wins over the env)", envHits, flagHits)
	}
}

// The API key goes to the base URL as a bearer token, so plain http is
// allowed only for localhost.
func TestBaseURL_Rejected(t *testing.T) {
	for _, u := range []string{"http://example.com", "ftp://example.com", "example.com", "https://", "https://user:pw@example.com"} {
		t.Run(u, func(t *testing.T) {
			t.Setenv("CONTEXT7_BASE_URL", "")
			var stderr bytes.Buffer
			if exit := run(&bytes.Buffer{}, &stderr, []string{"--no-cache", "--base-url", u, "docs", "/a/b", "x"}); exit != ExitUsage {
				t.Errorf("exit %d, want %d (stderr=%s)", exit, ExitUsage, stderr.String())
			}
			if strings.Contains(stderr.String(), "pw") {
				t.Errorf("stderr leaks the URL password: %q", stderr.String())
			}
		})
	}
}

func TestBaseURL_Accepted(t *testing.T) {
	for _, u := range []string{"https://ctx7.internal.example", "http://localhost:8080", "http://127.0.0.1:9", "http://[::1]:9"} {
		if _, err := checkBaseURL(u); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
}

// Responses from different base URLs must not share cache slots.
func TestBaseURL_SeparateCache(t *testing.T) {
	var aHits, bHits int
	a := baseURLServer(t, &aHits)
	b := baseURLServer(t, &bHits)
	t.Setenv("CONTEXT7_BASE_URL", "")
	prev := newCacheStore
	dir := t.TempDir()
	newCacheStore = func(*cobra.Command) *cache.FS { return &cache.FS{Dir: dir} }
	t.Cleanup(func() { newCacheStore = prev })

	for _, u := range []string{a.URL, b.URL, a.URL} {
		if exit := run(&bytes.Buffer{}, &bytes.Buffer{}, []string{"--base-url", u, "docs", "/a/b", "x"}); exit != 0 {
			t.Fatalf("%s: exit %d", u, exit)
		}
	}
	if aHits != 1 || bHits != 1 {
		t.Errorf("aHits=%d bHits=%d, want 1 and 1 (third call from cache)", aHits, bHits)
	}
}

// Commands that never call the API must not fail on a bad base URL setting.
func TestBaseURL_OfflineCommandsIgnoreIt(t *testing.T) {
	t.Setenv("CONTEXT7_BASE_URL", "http://example.com")
	for _, args := range [][]string{{"version"}, {"cache", "path"}, {"help"}, {"docs", "--help"}} {
		var stderr bytes.Buffer
		if exit := run(&bytes.Buffer{}, &stderr, args); exit != 0 {
			t.Errorf("%v: exit %d stderr=%s", args, exit, stderr.String())
		}
	}
	if exit := run(&bytes.Buffer{}, &bytes.Buffer{}, []string{"docs", "/a/b", "x"}); exit != ExitUsage {
		t.Errorf("docs with a bad base URL: exit %d, want %d", exit, ExitUsage)
	}
}
