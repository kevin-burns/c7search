package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kevin-burns/c7search/internal/cache"
	"github.com/kevin-burns/c7search/internal/client"
	"github.com/kevin-burns/c7search/internal/output"
)

const docsCacheTTL = 24 * time.Hour

func newDocsCmd() *cobra.Command {
	var topic string

	cmd := &cobra.Command{
		Use:   "docs <library-id> <question...>",
		Short: "Fetch documentation for a Context7 library ID",
		Long: `Fetch documentation that answers a question. Library IDs look like
/vercel/next.js or @types/node — leading slash optional, case-insensitive.
The question is required; the words after the ID are joined into one.`,
		Example: `  c7search docs /vercel/next.js "app router middleware"
  c7search docs /vercel/next.js routing --json`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			question, err := docsQuestion(cmd, args[1:], topic)
			if err != nil {
				return err
			}
			warnTokensDeprecated(cmd)

			c := newAPIClient(cmd)
			store := newCacheStore(cmd)

			format := resolveFormat(cmd, output.FormatMarkdown)
			wireFormat := "txt"
			if format == output.FormatJSON {
				wireFormat = "json"
			}

			ctx, cancel := context.WithTimeout(cmd.Context(), client.TimeoutDocs)
			defer cancel()

			doc, err := fetchDocs(ctx, c, store, resolveAPIKey(cmd), id,
				client.DocsOptions{Topic: question, Format: wireFormat})
			if err != nil {
				return err
			}
			return output.RenderDoc(cmd.OutOrStdout(), doc, format)
		},
	}
	// --topic was the only way to give the question up to v0.2.1. It stays
	// as a hidden alias so those scripts keep working.
	cmd.Flags().StringVar(&topic, "topic", "", "the question (deprecated: give it after the library ID)")
	_ = cmd.Flags().MarkHidden("topic")
	addDeprecatedTokensFlag(cmd)
	return cmd
}

// docsQuestion returns the question for `docs`: the words after the library
// ID, or the hidden --topic. /v2/context requires `query`, so a missing or
// blank question is a usage error, returned before any request is sent.
func docsQuestion(cmd *cobra.Command, words []string, topic string) (string, error) {
	question := strings.TrimSpace(strings.Join(words, " "))
	if cmd.Flags().Changed("topic") {
		if question != "" {
			return "", usageErr(errors.New("give the question once: after the library ID or with --topic, not both"))
		}
		question = strings.TrimSpace(topic)
	}
	if question == "" {
		return "", usageErr(errors.New(`missing question: c7search docs <library-id> <question>, e.g. c7search docs /vercel/next.js "app router"`))
	}
	return question, nil
}

// addDeprecatedTokensFlag keeps --tokens parseable for scripts from v0.2.
// /v2/context has no token budget, so the value is never sent.
func addDeprecatedTokensFlag(cmd *cobra.Command) {
	cmd.Flags().Int("tokens", 0, "no effect: /v2/context has no token budget")
	_ = cmd.Flags().MarkHidden("tokens")
}

// warnTokensDeprecated writes the --tokens notice to stderr. Not cobra's
// MarkDeprecated: cobra prints that notice to the out writer once SetOut
// is called (run() does), and it would land in the docs on stdout.
func warnTokensDeprecated(cmd *cobra.Command) {
	if cmd.Flags().Changed("tokens") {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(),
			"warning: --tokens has no effect and will be removed: the Context7 /v2/context endpoint has no token budget")
	}
}

// fetchDocs runs the docs request through the v2 unified context endpoint
// (matches github.com/intellectronica/agent-skills/skills/context7) with a
// per-API-key-scoped cache. The cache key includes a "v2" tag so an old
// disk cache from the v1 era is treated as a clean miss.
func fetchDocs(ctx context.Context, c *client.Client, store *cache.FS, apiKey, id string, opts client.DocsOptions) (client.Doc, error) {
	key := cache.Key("docs-v2",
		apiKeyScope(apiKey),
		client.NormalizeLibraryID(id),
		opts.Topic,
		opts.Format,
	)
	var cached client.Doc
	if hit, _ := store.Get(key, &cached); hit {
		return cached, nil
	}
	doc, err := c.DocsV2(ctx, id, opts)
	if err != nil {
		return client.Doc{}, fmt.Errorf("fetch docs for %s: %w", client.NormalizeLibraryID(id), err)
	}
	_ = store.Put(key, docsCacheTTL, doc)
	return doc, nil
}
