// Package secret implements `fjo secret` (IMPLEMENTATION §5.8, Phase 6e).
package secret

import (
	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/output"
)

// NewView projects Forgejo metadata into the sanitized form used by every
// secret output.
func NewView(s api.Secret) output.Secret {
	s.Name = cmdutil.OneLine(s.Name)
	return output.NewSecret(s)
}

// NewCmd returns the `secret` command group.
func NewCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "secret <command>",
		Short: "Work with repository Actions secrets",
		Long: `Work with repository Actions secrets.

The repository is taken from -R/--repo or the current directory. Listing and
changing secrets requires admin permission on the repository.`,
	}
	cmd.AddCommand(newListCmd(f))
	cmd.AddCommand(newSetCmd(f))
	cmd.AddCommand(newDeleteCmd(f))
	return cmd
}
