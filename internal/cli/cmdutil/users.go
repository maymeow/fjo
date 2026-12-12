package cmdutil

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

var repoPermissions = []string{"read", "write", "admin"}

// CheckPermission validates a --permission value of a team or collaborator.
func CheckPermission(value string) error {
	if slices.Contains(repoPermissions, value) {
		return nil
	}
	return fjoerr.Usage("invalid --permission %q: use \"read\", \"write\" or \"admin\"", value)
}

// WriteUsers prints users as JSON (the output.OrgMember schema) or as a
// LOGIN / FULL NAME table. empty is printed on stderr when there are none.
func WriteUsers(ctx context.Context, f *app.Factory, users []api.User, jsonFlags *output.JSONFlags, noPager bool, empty string) error {
	if jsonFlags.Changed() {
		items := make([]output.OrgMember, 0, len(users))
		for _, u := range users {
			items = append(items, output.NewOrgMember(u))
		}
		return jsonFlags.Write(ctx, f.IO.Out, items, JSONOptions(f))
	}
	if len(users) == 0 {
		_, err := fmt.Fprintln(f.IO.ErrOut, OneLine(empty))
		return err
	}
	table := output.Table{Headers: []string{"LOGIN", "FULL NAME"}}
	for _, u := range users {
		table.Rows = append(table.Rows, []output.Cell{
			output.Text(OneLine(u.Login)),
			output.Text(OneLine(u.FullName)),
		})
	}
	return Page(ctx, f, noPager, func(w io.Writer) error {
		return table.Print(w, TableOptions(f))
	})
}
