package cli

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kevin-burns/c7search/internal/cache"
	"github.com/kevin-burns/c7search/internal/client"
	"github.com/kevin-burns/c7search/internal/output"
)

const resolveCacheTTL = 6 * time.Hour

func newResolveCmd() *cobra.Command {
	var (
		limit       int
		libraryName string
	)
	cmd := &cobra.Command{
		Use:   "resolve <library-name> [question...]",
		Short: "Find Context7 library IDs for a library name",
		Long: `Find Context7 library IDs for a library name.

The first argument is the library name. The words after it are an optional
question: Context7 uses it to rank the results. Quote a name that has
spaces, for example "react native".`,
		Example: `  c7search resolve next.js
  c7search resolve next.js app router middleware --json --limit 1`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			name, question, err := resolveArgs(cmd, args, libraryName)
			if err != nil {
				return err
			}
			c := newAPIClient(cmd)
			store := newCacheStore(cmd)

			ctx, cancel := context.WithTimeout(cmd.Context(), client.TimeoutResolve)
			defer cancel()

			libs, err := resolveLibraries(ctx, c, store, resolveAPIKey(cmd), name, question)
			if err != nil {
				return err
			}
			if len(libs) == 0 {
				return errNoResults
			}
			return output.RenderLibraries(cmd.OutOrStdout(), libs, resolveFormat(cmd, output.FormatText), limit)
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 10, "max results to display (0 = unlimited)")
	// --library-name was the only way to reach v2 search up to v0.3.0. It
	// stays as a hidden alias: with it, every positional word is the question.
	cmd.Flags().StringVar(&libraryName, "library-name", "", "the library name (deprecated: give it as the first argument)")
	_ = cmd.Flags().MarkHidden("library-name")
	return cmd
}

// resolveArgs splits the arguments of `resolve` into the library name and
// the question. A missing or blank name is a usage error, returned before
// any request is sent.
func resolveArgs(cmd *cobra.Command, args []string, libraryName string) (name, question string, err error) {
	if cmd.Flags().Changed("library-name") {
		name = strings.TrimSpace(libraryName)
		question = strings.TrimSpace(strings.Join(args, " "))
	} else if len(args) > 0 {
		name = strings.TrimSpace(args[0])
		question = strings.TrimSpace(strings.Join(args[1:], " "))
	}
	if name == "" {
		return "", "", usageErr(errors.New(`missing library name: c7search resolve <library-name> [question], e.g. c7search resolve next.js "app router"`))
	}
	return name, question, nil
}

// resolveLibraries runs Search through the cache. The cache key namespaces
// on the API-key identity so anonymous and keyed callers don't poison each
// other's cache. Name and question are whitespace-collapsed and lowered so
// "Next.js  app" hits the same slot as "next.js app"; an empty question is
// keyed as the name, which is what Search sends.
func resolveLibraries(ctx context.Context, c *client.Client, store *cache.FS, apiKey, libraryName, question string) ([]client.Library, error) {
	if strings.TrimSpace(question) == "" {
		question = libraryName
	}
	key := cache.Key("search-v2", apiKeyScope(apiKey), normalizeQuery(libraryName), normalizeQuery(question))
	var cached []client.Library
	if hit, _ := store.Get(key, &cached); hit {
		return cached, nil
	}
	libs, err := c.Search(ctx, libraryName, question)
	if err != nil {
		return nil, err
	}
	_ = store.Put(key, resolveCacheTTL, libs) // cache failure is non-fatal
	return libs, nil
}

// normalizeQuery lowers and collapses runs of whitespace.
func normalizeQuery(q string) string {
	return strings.Join(strings.Fields(strings.ToLower(q)), " ")
}
