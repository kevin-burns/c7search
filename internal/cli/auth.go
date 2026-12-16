package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kevin-burns/c7search/internal/client"
	"github.com/kevin-burns/c7search/internal/redact"
)

func newAuthCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Inspect API-key configuration and connectivity",
	}
	cmd.AddCommand(newAuthStatusCmd())
	return cmd
}

func newAuthStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show whether an API key is loaded and whether the API responds",
		RunE: func(cmd *cobra.Command, args []string) error {
			key := resolveAPIKey(cmd)
			flagSet, _ := cmd.Flags().GetString("api-key")
			out := cmd.OutOrStdout()
			source := "anonymous (no key)"
			switch {
			case flagSet != "":
				source = "--api-key flag"
			case key != "":
				source = "$CONTEXT7_API_KEY"
			}

			_, _ = fmt.Fprintf(out, "key:    %s\n", redact.RedactAPIKey(key))
			_, _ = fmt.Fprintf(out, "source: %s\n", source)

			c := newAPIClient(cmd)
			ctx, cancel := context.WithTimeout(cmd.Context(), client.TimeoutAuth)
			defer cancel()

			if err := c.Verify(ctx); err != nil {
				if errors.Is(err, client.ErrUnauthorized) {
					_, _ = fmt.Fprintln(out, "status: invalid key")
					return silentWrap(err)
				}
				_, _ = fmt.Fprintf(out, "status: API unreachable (%v)\n", err)
				return silentWrap(err)
			}
			_, _ = fmt.Fprintln(out, "status: ok")
			_, _ = fmt.Fprintln(out, usageLine(ctx, c, key))
			return nil
		},
	}
}

// usageLine describes this month's requests from /api/v2/usage. The
// endpoint needs a key. A failure is reported, not returned: the key and
// the API already checked out.
func usageLine(ctx context.Context, c *client.Client, key string) string {
	if key == "" {
		return "usage:  needs an API key"
	}
	u, err := c.Usage(ctx)
	if err != nil {
		return fmt.Sprintf("usage:  unavailable (%v)", err)
	}
	resets := u.UsageResetsAt.UTC().Format("2006-01-02")
	if u.Member.IncludedInPlan == 0 { // payg includes no requests
		return fmt.Sprintf("usage:  %d requests this month (%s plan, resets %s)", u.Member.Requests, u.Plan, resets)
	}
	return fmt.Sprintf("usage:  %d of %d requests this month (%s plan, resets %s)",
		u.Member.Requests, u.Member.IncludedInPlan, u.Plan, resets)
}
