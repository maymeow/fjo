package variable

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

type setOptions struct {
	repo     string
	body     string
	bodyFile string
}

func newSetCmd(f *app.Factory) *cobra.Command {
	var o setOptions
	cmd := &cobra.Command{
		Use:   "set <name>",
		Short: "Create or update a repository Actions variable",
		Long: `Create or update a repository Actions variable.

The value comes from --body, --body-file, or standard input. With neither
flag, non-TTY input reads standard input and a TTY prompts visibly. Only an
explicit empty --body is allowed; other sources trim trailing CR/LF and reject
empty input.`,
		Example: `  fjo variable set TOKEN --body 'value'
  fjo variable set TOKEN --body ''
  fjo variable set TOKEN --body-file ./value.txt
  fjo variable set TOKEN --body-file - < ./value.txt
  fjo variable set TOKEN < ./value.txt`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSet(cmd.Context(), f, cmd, o, args[0])
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	cmd.Flags().StringVar(&o.body, "body", "", "Value of the variable")
	cmd.Flags().StringVar(&o.bodyFile, "body-file", "", "Read the value from a file (\"-\" reads standard input)")
	return cmd
}

func runSet(ctx context.Context, f *app.Factory, cmd *cobra.Command, o setOptions, name string) error {
	if err := cmdutil.RequireNames("variable", name); err != nil {
		return err
	}
	value, err := readSetValue(ctx, f, cmd, o)
	if err != nil {
		return err
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	createErr := client.CreateRepoVariable(ctx, ref.Owner, ref.Name, name, value)
	if createErr == nil {
		cmdutil.ReportAction(f, "Created variable", name)
		return nil
	}
	var apiErr *api.APIError
	if !errors.As(createErr, &apiErr) || apiErr.StatusCode != http.StatusConflict {
		return createErr
	}
	if err := client.UpdateRepoVariable(ctx, ref.Owner, ref.Name, name, value); err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Updated variable", name)
	return nil
}

func readSetValue(ctx context.Context, f *app.Factory, cmd *cobra.Command, o setOptions) (string, error) {
	bodySet := cmd.Flags().Changed("body")
	fileSet := cmd.Flags().Changed("body-file")
	switch {
	case bodySet && fileSet:
		return "", fjoerr.Usage("--body and --body-file cannot be used together")
	case fileSet && o.bodyFile == "":
		return "", fjoerr.Usage("--body-file cannot be empty: pass a file path or \"-\" for standard input")
	case bodySet:
		return o.body, nil
	case fileSet || !f.IO.IsStdinTTY():
		path := o.bodyFile
		if !fileSet {
			path = "-"
		}
		raw, err := cmdutil.ReadBody(ctx, f, &output.BodyOptions{BodyFile: path})
		if err != nil {
			return "", err
		}
		return cleanVariableInput(raw)
	default:
		if !f.IO.CanPrompt() {
			return "", fjoerr.Usage("cannot prompt for the variable value when not running interactively").
				WithHint("pass the value with --body or --body-file, or pipe it to standard input")
		}
		raw, err := f.Prompter.Input("Paste your variable")
		if err != nil {
			return "", err
		}
		return cleanVariableInput(raw)
	}
}

func cleanVariableInput(raw string) (string, error) {
	value := strings.TrimRight(raw, "\r\n")
	if value == "" {
		return "", fjoerr.Usage(`variable value must not be empty; pass --body "" to explicitly set an empty value`)
	}
	return value, nil
}
