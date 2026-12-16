// Package sshkey implements `fjo ssh-key` (IMPLEMENTATION §5.8, Phase 6c).
package sshkey

import (
	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/app"
)

// NewCmd returns the `ssh-key` command group.
func NewCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ssh-key <command>",
		Short: "Work with your SSH keys",
		Long: `Work with the SSH keys of the authenticated user.

All commands target the host selected by --hostname (default: FJO_HOST,
defaults.host).`,
	}
	cmd.AddCommand(
		newListCmd(f),
		newAddCmd(f),
		newDeleteCmd(f),
	)
	return cmd
}
