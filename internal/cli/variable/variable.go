// Package variable implements `fjo variable` (IMPLEMENTATION §5.8, Phase 6e).
package variable

import (
	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/output"
)

// NewView projects Forgejo variables into the sanitized form used by every
// variable output.
func NewView(v api.ActionVariable) output.Variable {
	projected := output.NewVariable(v)
	projected.Name = cmdutil.OneLine(projected.Name)
	projected.Value = output.Sanitize(projected.Value)
	return projected
}

// NewCmd returns the `variable` command group.
func NewCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "variable <command>",
		Short: "Work with repository Actions variables",
		Long: `Work with repository Actions variables.

The repository is taken from -R/--repo or the current directory. Listing and
changing variables requires admin permission on the repository.`,
	}
	cmd.AddCommand(newListCmd(f))
	cmd.AddCommand(newSetCmd(f))
	return cmd
}
