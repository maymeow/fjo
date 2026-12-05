// Package release implements Forgejo release commands.
package release

import (
	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/app"
)

// NewCmd returns the release command group.
func NewCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{Use: "release <command>", Short: "Work with Forgejo releases"}
	cmd.AddCommand(newListCmd(f), newViewCmd(f), newCreateCmd(f), newEditCmd(f), newDeleteCmd(f),
		newUploadCmd(f), newDeleteAssetCmd(f), newDownloadCmd(f))
	return cmd
}
