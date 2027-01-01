// Package variable implements `fjo variable` (IMPLEMENTATION §5.8, Phase 6e).
package variable

import (
	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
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

// addVariableJSONFlags retains usage classification because JSON flags are
// installed before the command inherits its parent's flag error handler.
func addVariableJSONFlags(cmd *cobra.Command) *output.JSONFlags {
	flags := output.AddJSONFlags(cmd, output.VariableFields)
	original := cmd.FlagErrorFunc()
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		flagErr := original(c, err)
		if flagErr == nil || fjoerr.KindOf(flagErr) == fjoerr.KindUsage {
			return flagErr
		}
		return fjoerr.Usage("%s", flagErr.Error())
	})
	return flags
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
	cmd.AddCommand(newGetCmd(f))
	cmd.AddCommand(newSetCmd(f))
	cmd.AddCommand(newDeleteCmd(f))
	return cmd
}
