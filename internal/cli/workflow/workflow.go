// Package workflow implements Forgejo Actions workflow commands. Forgejo has
// no workflow objects: a workflow is identified by its file name.
package workflow

import (
	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/app"
)

// NewCmd returns the workflow command group.
func NewCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{Use: "workflow <command>", Short: "Work with Forgejo Actions workflows"}
	cmd.AddCommand(newRunCmd(f))
	return cmd
}
