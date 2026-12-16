package cli

import (
	"strings"
	"testing"
)

func TestExtractTopic(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"how do I do middleware in next.js", "middleware next.js"},
		{"What are React hooks?", "react hooks"},
		{"", ""},
		{"a an the of for", ""},
	}
	for _, c := range cases {
		got := extractTopic(c.in)
		if got != c.want {
			t.Errorf("extractTopic(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestExtractTopic_Cap(t *testing.T) {
	long := strings.Repeat("token ", 50)
	got := extractTopic(long)
	if len(got) > 80 {
		t.Errorf("expected cap at 80 chars, got %d", len(got))
	}
}
