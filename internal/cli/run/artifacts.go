package run

import (
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

func newArtifactsCmd(f *app.Factory) *cobra.Command {
	var repo, name string
	var noPager bool
	cmd := &cobra.Command{Use: "artifacts [<run-id>]", Short: "List the artifacts of a workflow run (Forgejo 17)", Args: cobra.MaximumNArgs(1)}
	cmdutil.AddRepoFlag(cmd, &repo)
	cmd.Flags().StringVarP(&name, "name", "n", "", "Only artifacts with this name")
	cmd.Flags().BoolVar(&noPager, "no-pager", false, "Disable the pager")
	jsonFlags := output.AddJSONFlags(cmd, output.ArtifactFields)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		client, ref, err := cmdutil.ResolveClient(ctx, f, repo)
		if err != nil {
			return err
		}
		if err := requireSupport(ctx, client, "run artifacts", func(c api.Capabilities) api.Support { return c.ActionsArtifacts }); err != nil {
			return err
		}
		id, err := runIDFromArgs(ctx, f, client, ref, args)
		if err != nil {
			return err
		}
		artifacts, err := client.ListRunArtifacts(ctx, ref.Owner, ref.Name, id, name, 0)
		if fjoerr.KindOf(err) == fjoerr.KindNotFound {
			return fjoerr.Wrap(fjoerr.KindNotFound, err, "run %d not found in %s", id, ref.FullName())
		}
		if err != nil {
			return err
		}
		if jsonFlags.Changed() {
			return jsonFlags.Write(ctx, f.IO.Out, output.NewArtifacts(artifacts), cmdutil.JSONOptions(f))
		}
		if len(artifacts) == 0 {
			_, err := fmt.Fprintf(f.IO.ErrOut, "run %d has no artifacts\n", id)
			return err
		}
		table := artifactTable(artifacts)
		return cmdutil.Page(ctx, f, noPager, func(w io.Writer) error {
			return table.Print(w, cmdutil.TableOptions(f))
		})
	}
	return cmd
}

func artifactTable(artifacts []api.ActionArtifact) output.Table {
	table := output.Table{Headers: []string{"NAME", "SIZE", "EXPIRED", "EXPIRES AT", "ID"}}
	for _, a := range artifacts {
		expires := ""
		if !a.ExpiresAt.IsZero() && a.ExpiresAt.Unix() > 0 {
			expires = a.ExpiresAt.Format(time.RFC3339)
		}
		expired := output.Text("no")
		if a.Expired {
			expired = output.Styled(output.ColorRed, "yes")
		}
		table.Rows = append(table.Rows, []output.Cell{
			output.Text(cmdutil.OneLine(a.Name)), output.Text(strconv.FormatInt(a.SizeInBytes, 10)),
			expired, output.Text(expires), output.Text(strconv.FormatInt(a.ID, 10)),
		})
	}
	return table
}
