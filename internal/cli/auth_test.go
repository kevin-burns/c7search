package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/kevin-burns/c7search/internal/client"
)

// T2: when the API rejects the key (401), the user should see "status:
// invalid key" once on stdout and NO duplicate "error: ..." line on
// stderr. Process must still exit 3.
func TestAuthStatus_InvalidKey_NoStderrEcho(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_api_key","message":"Invalid API key"}`))
	}))
	t.Cleanup(srv.Close)

	prev := newAPIClient
	newAPIClient = func(cmd *cobra.Command) *client.Client {
		return client.New(client.Options{
			BaseURL:    srv.URL,
			HTTPClient: srv.Client(),
			MaxRetries: 0,
			APIKey:     "ctx7sk-bogus",
		})
	}
	t.Cleanup(func() { newAPIClient = prev })

	var stdout, stderr bytes.Buffer
	exit := run(&stdout, &stderr, []string{"--api-key", "ctx7sk-bogus", "auth", "status"})

	if exit != ExitAuth {
		t.Errorf("expected exit code %d, got %d", ExitAuth, exit)
	}
	if !strings.Contains(stdout.String(), "status: invalid key") {
		t.Errorf("status line missing from stdout; stdout=%q", stdout.String())
	}
	if strings.Contains(stderr.String(), "error:") {
		t.Errorf("stderr should not echo error after status line; stderr=%q", stderr.String())
	}
}

// auth status shows this month's usage from /api/v2/usage when a key is
// set. The endpoint needs a key, so without one it says so. A failing
// usage call is reported but does not change the exit code: the key and
// the API already checked out.
func TestAuthStatus_Usage(t *testing.T) {
	usageOK := func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"plan":"free","usageResetsAt":"2026-11-01T00:00:00.000Z",
			"member":{"requests":412,"includedInPlan":1000},"teamspace":{"daily":[]}}`))
	}
	usageFail := func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"internal_error","message":"boom"}`))
	}
	cases := []struct {
		name    string
		args    []string
		usage   func(http.ResponseWriter)
		want    string
		noUsage bool
	}{
		{"key, usage ok", []string{"--api-key", "ctx7sk-x", "auth", "status"}, usageOK,
			"usage:  412 of 1000 requests this month (free plan, resets 2026-11-01)", false},
		{"key, usage fails", []string{"--api-key", "ctx7sk-x", "auth", "status"}, usageFail,
			"usage:  unavailable", false},
		{"key, payg plan", []string{"--api-key", "ctx7sk-x", "auth", "status"}, func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"plan":"payg","usageResetsAt":"2026-11-01T00:00:00.000Z",
				"member":{"requests":50,"includedInPlan":0},"teamspace":{"daily":[]}}`))
		}, "usage:  50 requests this month (payg plan, resets 2026-11-01)", false},
		{"no key", []string{"auth", "status"}, usageOK, "usage:  needs an API key", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CONTEXT7_API_KEY", "")
			f := newFakeAPI(t)
			var usageCalls int
			f.handle(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v2/usage" {
					usageCalls++
					tc.usage(w)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"results":[]}`))
			})
			var stdout, stderr bytes.Buffer
			if exit := run(&stdout, &stderr, tc.args); exit != 0 {
				t.Fatalf("exit %d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
			}
			if !strings.Contains(stdout.String(), tc.want) {
				t.Errorf("stdout %q, want a line %q", stdout.String(), tc.want)
			}
			if tc.noUsage && usageCalls != 0 {
				t.Errorf("usage called without a key")
			}
		})
	}
}
