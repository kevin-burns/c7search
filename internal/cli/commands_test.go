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
	"github.com/kevin-burns/c7search/internal/client"
)

// fakeAPI installs a test HTTP server and rebinds newAPIClient/newCacheStore
// for the duration of t. Returns the server so individual tests can swap
// handlers when they need per-test behavior.
type fakeAPI struct {
	srv     *httptest.Server
	handler http.Handler
}

func newFakeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	f := &fakeAPI{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.handler.ServeHTTP(w, r)
	}))
	t.Cleanup(f.srv.Close)

	prevAPI := newAPIClient
	newAPIClient = func(cmd *cobra.Command) *client.Client {
		return client.New(client.Options{
			BaseURL:    f.srv.URL,
			HTTPClient: f.srv.Client(),
			MaxRetries: 0,
			APIKey:     resolveAPIKey(cmd),
			Logger:     newDebugLogger(cmd),
		})
	}
	t.Cleanup(func() { newAPIClient = prevAPI })

	prevCache := newCacheStore
	tmp := t.TempDir()
	newCacheStore = func(cmd *cobra.Command) *cache.FS {
		if noCacheFlag(cmd) {
			return nil
		}
		return &cache.FS{Dir: tmp}
	}
	t.Cleanup(func() { newCacheStore = prevCache })

	return f
}

func (f *fakeAPI) handle(h http.HandlerFunc) { f.handler = h }

// ---- resolve ---------------------------------------------------------------

func TestResolve_Happy_Text(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/libs/search" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"id":"/vercel/next.js","trustScore":10,"totalSnippets":42,"stars":1000}]}`))
	})

	var stdout, stderr bytes.Buffer
	exit := run(&stdout, &stderr, []string{"resolve", "next.js"})
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if !strings.Contains(stdout.String(), "/vercel/next.js") {
		t.Errorf("stdout missing id: %s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "trust=10.0") {
		t.Errorf("stdout missing trust: %s", stdout.String())
	}
}

func TestResolve_Empty_ExitOne(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[]}`))
	})

	var stdout, stderr bytes.Buffer
	exit := run(&stdout, &stderr, []string{"resolve", "totally-fake-lib"})
	if exit != ExitNoResults {
		t.Errorf("expected exit %d, got %d (stderr=%s)", ExitNoResults, exit, stderr.String())
	}
}

func TestResolve_Unauthorized_ExitThree(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"Invalid API key"}`))
	})

	exit := run(&bytes.Buffer{}, &bytes.Buffer{}, []string{"resolve", "x"})
	if exit != ExitAuth {
		t.Errorf("expected exit %d, got %d", ExitAuth, exit)
	}
}

func TestResolve_RateLimited_ExitTwo(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte("rate limited"))
	})

	exit := run(&bytes.Buffer{}, &bytes.Buffer{}, []string{"resolve", "x"})
	if exit != ExitAPI {
		t.Errorf("expected exit %d, got %d", ExitAPI, exit)
	}
}

func TestResolve_JSONFormat(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"id":"/a/b","trustScore":7}]}`))
	})

	var stdout bytes.Buffer
	if exit := run(&stdout, &bytes.Buffer{}, []string{"--json", "resolve", "x"}); exit != 0 {
		t.Fatalf("exit=%d", exit)
	}
	var got []map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("output not JSON: %v\n%s", err, stdout.String())
	}
	if len(got) != 1 || got[0]["id"] != "/a/b" {
		t.Errorf("unexpected JSON: %+v", got)
	}
}

func TestResolve_NoCache_BypassesCache(t *testing.T) {
	f := newFakeAPI(t)
	calls := 0
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"id":"/a/b","trustScore":7}]}`))
	})

	for i := 0; i < 3; i++ {
		if exit := run(&bytes.Buffer{}, &bytes.Buffer{}, []string{"--no-cache", "resolve", "x"}); exit != 0 {
			t.Fatalf("iter %d exit %d", i, exit)
		}
	}
	if calls != 3 {
		t.Errorf("--no-cache did not bypass cache: calls=%d", calls)
	}
}

func TestResolve_CacheHit_SuppressesSecondRequest(t *testing.T) {
	f := newFakeAPI(t)
	calls := 0
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"id":"/a/b","trustScore":7}]}`))
	})

	for i := 0; i < 3; i++ {
		if exit := run(&bytes.Buffer{}, &bytes.Buffer{}, []string{"resolve", "same-query"}); exit != 0 {
			t.Fatalf("iter %d exit %d", i, exit)
		}
	}
	if calls != 1 {
		t.Errorf("expected 1 upstream call (rest from cache), got %d", calls)
	}
}

// resolve <library-name> [question...] (like ctx7 `library <name> [query]`):
// the first argument is the library name, the words after it are the
// question. Without a question the name is sent as the query, because the
// spec requires one. --library-name is a hidden alias from v0.2: with it,
// every positional word is the question.
func TestResolve_ArgumentShape(t *testing.T) {
	cases := []struct {
		name      string
		args      []string
		wantName  string
		wantQuery string
	}{
		{"name only", []string{"resolve", "next.js"}, "next.js", "next.js"},
		{"name and question", []string{"resolve", "next.js", "app", "router"}, "next.js", "app router"},
		{"quoted name", []string{"resolve", "react native", "navigation"}, "react native", "navigation"},
		{"hidden --library-name", []string{"resolve", "--library-name", "next.js", "app router"}, "next.js", "app router"},
		{"--library-name, no question", []string{"resolve", "--library-name", "next.js"}, "next.js", "next.js"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeAPI(t)
			var path, gotName, gotQuery string
			f.handle(func(w http.ResponseWriter, r *http.Request) {
				path = r.URL.Path
				gotName = r.URL.Query().Get("libraryName")
				gotQuery = r.URL.Query().Get("query")
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"results":[{"id":"/vercel/next.js","trustScore":9}]}`))
			})
			var stderr bytes.Buffer
			if exit := run(&bytes.Buffer{}, &stderr, append([]string{"--no-cache"}, tc.args...)); exit != 0 {
				t.Fatalf("exit %d stderr=%s", exit, stderr.String())
			}
			if path != "/api/v2/libs/search" {
				t.Errorf("path %s", path)
			}
			if gotName != tc.wantName || gotQuery != tc.wantQuery {
				t.Errorf("libraryName=%q query=%q, want %q %q", gotName, gotQuery, tc.wantName, tc.wantQuery)
			}
		})
	}
}

func TestResolve_NoName_UsageNoRequest(t *testing.T) {
	for name, args := range map[string][]string{
		"no args":            {"resolve"},
		"blank name":         {"resolve", "  "},
		"blank library-name": {"resolve", "--library-name", " ", "x"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeAPI(t)
			var calls int
			f.handle(func(w http.ResponseWriter, r *http.Request) { calls++ })
			if exit := run(&bytes.Buffer{}, &bytes.Buffer{}, args); exit != ExitUsage {
				t.Errorf("exit %d, want %d", exit, ExitUsage)
			}
			if calls != 0 {
				t.Errorf("expected no request, got %d", calls)
			}
		})
	}
}

func TestResolve_LibraryNameHiddenFromHelp(t *testing.T) {
	var stdout bytes.Buffer
	if exit := run(&stdout, &bytes.Buffer{}, []string{"resolve", "--help"}); exit != 0 {
		t.Fatalf("exit %d", exit)
	}
	if strings.Contains(stdout.String(), "--library-name") {
		t.Errorf("resolve --help still lists --library-name:\n%s", stdout.String())
	}
}

// No command may call the v1 API any more: it is not in the public spec.
func TestNoV1Calls(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1") {
			t.Errorf("v1 call: %s", r.URL.Path)
		}
		if r.URL.Path == "/api/v2/libs/search" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[{"id":"/a/b","trustScore":9}]}`))
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	})
	for _, args := range [][]string{
		{"--no-cache", "resolve", "next.js"},
		{"--no-cache", "ask", "next.js routing"},
		{"--no-cache", "docs", "/a/b", "routing"},
		{"--api-key", "ctx7sk-x", "auth", "status"},
	} {
		_ = run(&bytes.Buffer{}, &bytes.Buffer{}, args)
	}
}

// ---- docs ------------------------------------------------------------------

func TestDocs_Happy_Text(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/context" {
			t.Errorf("unexpected path: %s (expected /api/v2/context)", r.URL.Path)
		}
		if got := r.URL.Query().Get("libraryId"); got != "/vercel/next.js" {
			t.Errorf("libraryId: %s", got)
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("# next.js docs\nhello"))
	})

	var stdout bytes.Buffer
	if exit := run(&stdout, &bytes.Buffer{}, []string{"docs", "/vercel/next.js", "routing"}); exit != 0 {
		t.Fatalf("exit %d", exit)
	}
	if !strings.HasPrefix(stdout.String(), "# next.js docs") {
		t.Errorf("body not streamed: %q", stdout.String())
	}
}

func TestDocs_NotFound_ExitTwo(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("Library not found"))
	})

	exit := run(&bytes.Buffer{}, &bytes.Buffer{}, []string{"docs", "/missing/lib", "anything"})
	if exit != ExitAPI {
		t.Errorf("expected exit %d, got %d", ExitAPI, exit)
	}
}

func TestDocs_JSONFormat(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/context" {
			t.Errorf("path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("type") != "json" {
			t.Errorf("expected type=json, got %s", r.URL.Query().Get("type"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"codeSnippets":[{"codeTitle":"x","codeLanguage":"go","codeList":[]}]}`))
	})

	var stdout bytes.Buffer
	if exit := run(&stdout, &bytes.Buffer{}, []string{"--json", "docs", "/a/b", "hello"}); exit != 0 {
		t.Fatalf("exit %d", exit)
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, stdout.String())
	}
	// V2 normalizes IDs with leading slash.
	if got["libraryId"] != "/a/b" {
		t.Errorf("unexpected libraryId: %+v", got)
	}
}

// The question is required: /v2/context rejects a request without `query`.
// It is positional (like ctx7 `docs <libraryId> <query>`); words after the
// ID are joined. --topic is kept as a hidden alias for scripts from v0.2.
func TestDocs_QuestionSetsQuery(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"positional one word", []string{"docs", "/vercel/next.js", "routing"}, "routing"},
		{"positional words joined", []string{"docs", "/vercel/next.js", "app", "router"}, "app router"},
		{"positional quoted", []string{"docs", "/vercel/next.js", "app router"}, "app router"},
		{"hidden --topic alias", []string{"docs", "/vercel/next.js", "--topic", "routing"}, "routing"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeAPI(t)
			var got string
			f.handle(func(w http.ResponseWriter, r *http.Request) {
				got = r.URL.Query().Get("query")
				w.Header().Set("Content-Type", "text/plain")
				_, _ = w.Write([]byte("ok"))
			})
			var stderr bytes.Buffer
			if exit := run(&bytes.Buffer{}, &stderr, append([]string{"--no-cache"}, tc.args...)); exit != 0 {
				t.Fatalf("exit %d stderr=%s", exit, stderr.String())
			}
			if got != tc.want {
				t.Errorf("query = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDocs_NoQuestion_UsageNoRequest(t *testing.T) {
	cases := map[string][]string{
		"no question":          {"docs", "/vercel/next.js"},
		"blank question":       {"docs", "/vercel/next.js", "  "},
		"blank --topic":        {"docs", "/vercel/next.js", "--topic", ""},
		"question and --topic": {"docs", "/vercel/next.js", "routing", "--topic", "routing"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFakeAPI(t)
			var calls int
			f.handle(func(w http.ResponseWriter, r *http.Request) { calls++ })
			var stderr bytes.Buffer
			if exit := run(&bytes.Buffer{}, &stderr, args); exit != ExitUsage {
				t.Errorf("exit %d, want %d (stderr=%s)", exit, ExitUsage, stderr.String())
			}
			if calls != 0 {
				t.Errorf("expected no request, got %d", calls)
			}
			if !strings.Contains(stderr.String(), "error:") {
				t.Errorf("expected an error line on stderr, got %q", stderr.String())
			}
		})
	}
}

// --tokens has no effect on /v2/context. It is still accepted so v0.2
// scripts do not break, but it is hidden, warns on stderr, and is not sent.
func TestDocsAsk_TokensDeprecated(t *testing.T) {
	cases := map[string][]string{
		"docs": {"--no-cache", "docs", "/vercel/next.js", "routing", "--tokens", "4000"},
		"ask":  {"--no-cache", "ask", "next.js routing", "--tokens", "4000"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFakeAPI(t)
			f.handle(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Has("tokens") {
					t.Errorf("tokens sent: %s", r.URL.RawQuery)
				}
				if r.URL.Path == "/api/v2/libs/search" {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"results":[{"id":"/vercel/next.js","trustScore":10,"totalSnippets":5}]}`))
					return
				}
				w.Header().Set("Content-Type", "text/plain")
				_, _ = w.Write([]byte("ok"))
			})
			var stderr bytes.Buffer
			if exit := run(&bytes.Buffer{}, &stderr, args); exit != 0 {
				t.Fatalf("exit %d stderr=%s", exit, stderr.String())
			}
			if !strings.Contains(stderr.String(), "--tokens") || !strings.Contains(stderr.String(), "no effect") {
				t.Errorf("expected a --tokens deprecation warning on stderr, got %q", stderr.String())
			}
		})
	}
}

func TestDocsAsk_TokensHiddenFromHelp(t *testing.T) {
	for _, sub := range []string{"docs", "ask"} {
		var stdout bytes.Buffer
		if exit := run(&stdout, &bytes.Buffer{}, []string{sub, "--help"}); exit != 0 {
			t.Fatalf("%s --help exit %d", sub, exit)
		}
		if strings.Contains(stdout.String(), "--tokens") {
			t.Errorf("%s --help still lists --tokens:\n%s", sub, stdout.String())
		}
	}
	var stdout bytes.Buffer
	_ = run(&stdout, &bytes.Buffer{}, []string{"docs", "--help"})
	if strings.Contains(stdout.String(), "--topic") {
		t.Errorf("docs --help still lists --topic:\n%s", stdout.String())
	}
}

// Cobra's own usage errors (wrong argument count, unknown flag) are usage
// errors too: exit 4, as the README exit-code table says. They exited 2
// up to v0.2.1.
func TestUsageErrors_ExitFour(t *testing.T) {
	cases := map[string][]string{
		"docs without id": {"docs"},
		"ask without arg": {"ask"},
		"unknown flag":    {"docs", "/a/b", "x", "--bogus"},
		"bad flag value":  {"resolve", "x", "--limit", "many"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			if exit := run(&bytes.Buffer{}, &bytes.Buffer{}, args); exit != ExitUsage {
				t.Errorf("exit %d, want %d", exit, ExitUsage)
			}
		})
	}
}

// ---- ask -------------------------------------------------------------------

// extractTopic drops stop-words; a question made only of stop-words would
// leave no query, and /v2/context rejects that. ask falls back to the
// whole question.
func TestAsk_StopwordQuestion_StillSendsQuery(t *testing.T) {
	f := newFakeAPI(t)
	var got string
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/libs/search" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[{"id":"/a/b","trustScore":10,"totalSnippets":5}]}`))
			return
		}
		got = r.URL.Query().Get("query")
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	})
	var stderr bytes.Buffer
	if exit := run(&bytes.Buffer{}, &stderr, []string{"--no-cache", "ask", "how do I"}); exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if got != "how do I" {
		t.Errorf("query = %q, want the whole question", got)
	}
}

// ask sends the stop-word-stripped question as libraryName and the whole
// question as query, then takes the server's first result: v2 ranks with
// an LLM, so a trust-score re-sort would undo it (live: trust sort picked
// a deepwiki mirror over /prefecthq/fastmcp).
func TestAsk_HappyPath(t *testing.T) {
	f := newFakeAPI(t)
	var gotName, gotQuery string
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/libs/search":
			gotName = r.URL.Query().Get("libraryName")
			gotQuery = r.URL.Query().Get("query")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[
				{"id":"/prefecthq/fastmcp","trustScore":9.2,"totalSnippets":11581},
				{"id":"/websites/deepwiki_jlowin_fastmcp","trustScore":9.7,"totalSnippets":940}
			]}`))
		case "/api/v2/context":
			if got := r.URL.Query().Get("libraryId"); got != "/prefecthq/fastmcp" {
				t.Errorf("libraryId %q, want the server's first result", got)
			}
			if r.URL.Query().Get("query") == "" {
				t.Errorf("ask should set query, got none")
			}
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("# tool docs"))
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	})

	var stdout, stderr bytes.Buffer
	exit := run(&stdout, &stderr, []string{"ask", "how do I register a tool in fastmcp"})
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if gotName != "register tool fastmcp" {
		t.Errorf("libraryName %q, want the stop-word-stripped question", gotName)
	}
	if gotQuery != "how do I register a tool in fastmcp" {
		t.Errorf("query %q, want the whole question", gotQuery)
	}
	if !strings.Contains(stderr.String(), "resolved: /prefecthq/fastmcp") {
		t.Errorf("expected resolution announcement on stderr; got %s", stderr.String())
	}
	if !strings.Contains(stdout.String(), "# tool docs") {
		t.Errorf("docs body missing from stdout: %s", stdout.String())
	}
}

func TestAsk_LibraryFlag(t *testing.T) {
	f := newFakeAPI(t)
	var gotName string
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/libs/search" {
			gotName = r.URL.Query().Get("libraryName")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[{"id":"/reactjs/react.dev","trustScore":10}]}`))
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	})
	var stderr bytes.Buffer
	if exit := run(&bytes.Buffer{}, &stderr, []string{"--no-cache", "ask", "--library", "react", "how to use useEffect cleanup"}); exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if gotName != "react" {
		t.Errorf("libraryName %q, want react", gotName)
	}
}

func TestAsk_NoCandidates_ExitOne(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[]}`))
	})

	exit := run(&bytes.Buffer{}, &bytes.Buffer{}, []string{"ask", "anything"})
	if exit != ExitNoResults {
		t.Errorf("expected exit %d, got %d", ExitNoResults, exit)
	}
}

// ---- cache + version (no upstream) -----------------------------------------

func TestCachePath_PrintsDir(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	if exit := run(&stdout, &bytes.Buffer{}, []string{"cache", "path"}); exit != 0 {
		t.Fatalf("exit %d", exit)
	}
	if !strings.Contains(stdout.String(), "c7search") {
		t.Errorf("expected c7search in output, got %q", stdout.String())
	}
}

func TestVersionCmd_PrintsBuild(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	if exit := run(&stdout, &bytes.Buffer{}, []string{"version"}); exit != 0 {
		t.Fatalf("exit %d", exit)
	}
	if !strings.HasPrefix(stdout.String(), "c7search ") {
		t.Errorf("unexpected version output: %q", stdout.String())
	}
}

// ---- version, language, redirect -------------------------------------------

func TestDocsAsk_TagAndLanguage(t *testing.T) {
	cases := map[string][]string{
		"docs": {"--no-cache", "docs", "/vercel/next.js", "routing", "--tag", "15.0.0", "--language", "TypeScript"},
		"ask":  {"--no-cache", "ask", "--library", "next.js", "routing", "--tag", "15.0.0", "--language", "TypeScript"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFakeAPI(t)
			var version, language string
			f.handle(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v2/libs/search" {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"results":[{"id":"/vercel/next.js","trustScore":9}]}`))
					return
				}
				version = r.URL.Query().Get("version")
				language = r.URL.Query().Get("language")
				w.Header().Set("Content-Type", "text/plain")
				_, _ = w.Write([]byte("ok"))
			})
			var stderr bytes.Buffer
			if exit := run(&bytes.Buffer{}, &stderr, args); exit != 0 {
				t.Fatalf("exit %d stderr=%s", exit, stderr.String())
			}
			if version != "15.0.0" || language != "TypeScript" {
				t.Errorf("version=%q language=%q", version, language)
			}
		})
	}
}

// The cache key must include --tag and --language: docs for v15 must not
// be served from the slot of v16.
func TestDocs_TagAndLanguage_InCacheKey(t *testing.T) {
	f := newFakeAPI(t)
	calls := 0
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	})
	for _, extra := range [][]string{nil, {"--tag", "15"}, {"--tag", "16"}, {"--tag", "16", "--language", "Go"}, {"--tag", "16"}} {
		args := append([]string{"docs", "/vercel/next.js", "routing"}, extra...)
		if exit := run(&bytes.Buffer{}, &bytes.Buffer{}, args); exit != 0 {
			t.Fatalf("%v: exit %d", extra, exit)
		}
	}
	if calls != 4 {
		t.Errorf("upstream calls %d, want 4 (the repeated --tag 16 comes from the cache)", calls)
	}
}

// docs --json adds the served version when the API reports one. Additive:
// libraryId, format and snippets stay.
func TestDocs_JSONIncludesVersion(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"libraryId":"/vercel/next.js@15.0.0",
			"version":{"libraryId":"/vercel/next.js/v15.0.8","requested":"15.0.0","served":"v15.0.8","status":"verified"},
			"codeSnippets":[{"codeTitle":"t","codeLanguage":"ts","codeList":[]}],"infoSnippets":[]}`))
	})
	var stdout bytes.Buffer
	if exit := run(&stdout, &bytes.Buffer{}, []string{"--json", "docs", "/vercel/next.js", "middleware", "--tag", "15.0.0"}); exit != 0 {
		t.Fatalf("exit %d", exit)
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	v, ok := got["version"].(map[string]any)
	if !ok || v["served"] != "v15.0.8" || v["status"] != "verified" {
		t.Errorf("version: %+v", got["version"])
	}
	for _, k := range []string{"libraryId", "format", "snippets"} {
		if _, ok := got[k]; !ok {
			t.Errorf("missing %q", k)
		}
	}
}

func TestDocs_Redirected_PrintsNewID(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusMovedPermanently)
		_, _ = w.Write([]byte(`{"error":"library_redirected","message":"Library /owner/repo has been redirected to this library: /new-owner/new-repo.","redirectUrl":"/new-owner/new-repo"}`))
	})
	var stdout, stderr bytes.Buffer
	exit := run(&stdout, &stderr, []string{"docs", "/owner/repo", "routing", "--tag", "15"})
	if exit != ExitAPI {
		t.Errorf("exit %d, want %d", exit, ExitAPI)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout must stay empty, got %q", stdout.String())
	}
	want := `c7search docs /new-owner/new-repo "routing" --tag "15"`
	if !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr %q does not suggest %q", stderr.String(), want)
	}
}
