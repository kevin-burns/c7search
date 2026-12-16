package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// resolveBaseURL applies the precedence --base-url > $CONTEXT7_BASE_URL >
// default. It returns "" for the default (https://context7.com, set by the
// client), else the checked URL without a trailing slash.
func resolveBaseURL(cmd *cobra.Command) (string, error) {
	raw, _ := cmd.Flags().GetString("base-url")
	if raw == "" {
		raw = os.Getenv("CONTEXT7_BASE_URL")
	}
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	return checkBaseURL(raw)
}

// checkBaseURL accepts an https URL, or http on a loopback host only: the
// API key goes to the base URL as a bearer token, and plain http elsewhere
// would send it in clear text. Errors never echo the URL, which may hold
// credentials.
func checkBaseURL(raw string) (string, error) {
	const want = "want https://host[:port][/path], or http:// on localhost"
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return "", usageErr(fmt.Errorf("invalid base URL: %s", want))
	}
	if u.User != nil {
		return "", usageErr(errors.New("invalid base URL: it must not contain a user name or password"))
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !isLoopback(u.Hostname()) {
			return "", usageErr(fmt.Errorf("invalid base URL: plain http would send the API key unencrypted; %s", want))
		}
	default:
		return "", usageErr(fmt.Errorf("invalid base URL: %s", want))
	}
	u.RawQuery, u.Fragment = "", ""
	return strings.TrimRight(u.String(), "/"), nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// cacheScope namespaces cache entries by API key and, when one is set, by
// base URL, so anonymous, keyed and self-hosted answers never share a slot.
// With the default base URL the scope is unchanged from earlier versions.
func cacheScope(cmd *cobra.Command) string {
	scope := apiKeyScope(resolveAPIKey(cmd))
	if base, _ := resolveBaseURL(cmd); base != "" {
		sum := sha256.Sum256([]byte(base))
		scope += "@" + hex.EncodeToString(sum[:])[:8]
	}
	return scope
}

// offlineAnnotation marks a command (and the commands below it) that never
// calls the API, so a bad base URL setting does not stop it.
var offlineAnnotation = map[string]string{"offline": "true"}

// offline reports whether cmd never calls the API: it or a parent carries
// offlineAnnotation, or it is cobra's help or completion command.
func offline(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		if c.Annotations["offline"] == "true" {
			return true
		}
		switch c.Name() {
		case "help", "completion", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
			return true
		}
	}
	return false
}
