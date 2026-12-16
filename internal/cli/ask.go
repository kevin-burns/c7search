package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/kevin-burns/c7search/internal/client"
	"github.com/kevin-burns/c7search/internal/output"
)

func newAskCmd() *cobra.Command {
	var topic, library string
	var lib libraryOpts

	cmd := &cobra.Command{
		Use:   "ask <question>",
		Short: "Resolve+fetch in one shot — find the best library and pull its docs",
		Long: `Find a library for a question and fetch its docs in one step.

ask sends the question, without stop-words, as the library name, and takes
the first result Context7 ranks for the question. When the library name is
not clear from the question, give it with --library, or use resolve and
docs.`,
		Example: `  c7search ask "how do I do middleware in next.js"
  c7search ask --library react "how do I clean up in useEffect"`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			question := strings.TrimSpace(strings.Join(args, " "))
			if question == "" {
				return usageErr(errors.New("missing question: c7search ask <question>"))
			}
			warnTokensDeprecated(cmd)
			apiKey := resolveAPIKey(cmd)
			c := newAPIClient(cmd)
			store := newCacheStore(cmd)

			ctx, cancel := context.WithTimeout(cmd.Context(), client.TimeoutDocs)
			defer cancel()

			name := strings.TrimSpace(library)
			if name == "" {
				name = extractTopic(question)
			}
			if name == "" {
				name = question
			}
			libs, err := resolveLibraries(ctx, c, store, apiKey, name, question)
			if err != nil {
				return err
			}
			// Keep the server's order: /v2/libs/search ranks for the
			// question with an LLM. A trust-score re-sort undoes that.
			if len(libs) == 0 {
				return errNoResults
			}
			pick := libs[0]

			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "resolved: %s  (trust=%.1f, snippets=%d)\n",
				pick.ID, pick.TrustScore, pick.TotalSnippets)

			format := resolveFormat(cmd, output.FormatMarkdown)
			wireFormat := "txt"
			if format == output.FormatJSON {
				wireFormat = "json"
			}
			// /v2/context requires a query. extractTopic can return ""
			// (a question of stop-words only); fall back to the question.
			effectiveTopic := strings.TrimSpace(topic)
			if effectiveTopic == "" {
				effectiveTopic = extractTopic(question)
			}
			if effectiveTopic == "" {
				effectiveTopic = question
			}

			doc, err := fetchDocs(ctx, c, store, apiKey, pick.ID,
				client.DocsOptions{Topic: effectiveTopic, Format: wireFormat, Version: lib.tag, Language: lib.language})
			if err != nil {
				return err
			}
			return output.RenderDoc(cmd.OutOrStdout(), doc, format)
		},
	}
	cmd.Flags().StringVar(&topic, "topic", "", "override the auto-derived topic")
	cmd.Flags().StringVar(&library, "library", "", "the library name to search for (default: made from the question)")
	addDeprecatedTokensFlag(cmd)
	lib.addFlags(cmd)
	return cmd
}

// extractTopic is a simple heuristic that picks meaningful tokens out of a
// natural-language question. Stop-words are dropped; the remainder is
// space-joined and capped. Documented as a heuristic — users can override
// with --topic.
func extractTopic(question string) string {
	stopwords := map[string]bool{
		"how": true, "do": true, "i": true, "to": true, "in": true, "with": true,
		"the": true, "a": true, "an": true, "of": true, "for": true, "is": true,
		"what": true, "are": true, "can": true, "?": true, "and": true,
	}
	fields := strings.Fields(strings.ToLower(question))
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimRight(f, "?.,;:")
		if stopwords[f] || len(f) < 2 {
			continue
		}
		out = append(out, f)
	}
	topic := strings.Join(out, " ")
	// Cap on rune boundary so multi-byte UTF-8 isn't sliced mid-codepoint.
	const maxBytes = 80
	if len(topic) > maxBytes {
		i := maxBytes
		for i > 0 && !utf8.RuneStart(topic[i]) {
			i--
		}
		topic = topic[:i]
	}
	return topic
}
