// Package webhook implements `fjo webhook` (IMPLEMENTATION §5.8, Phase 6d).
package webhook

import (
	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/app"
)

// NewCmd returns the `webhook` command group.
func NewCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "webhook <command>",
		Short: "Work with repository webhooks",
		Long: `Work with the webhooks of a repository.

The repository is taken from -R/--repo or the current directory. Listing and
changing webhooks requires admin permission on the repository.`,
	}
	cmd.AddCommand(
		newListCmd(f),
		newViewCmd(f),
		newCreateCmd(f),
		newEditCmd(f),
		newDeleteCmd(f),
		newTestCmd(f),
	)
	return cmd
}
