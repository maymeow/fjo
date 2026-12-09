package workflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
)

type runOptions struct {
	repo, ref     string
	rawFields     []string
	fields        []string
	jsonInputs    bool
	stdinConsumed bool
}

func newRunCmd(f *app.Factory) *cobra.Command {
	var o runOptions
	cmd := &cobra.Command{
		Use:   "run [<workflow-file>]",
		Short: "Trigger a workflow run",
		Long: `Trigger a workflow that has an "on: workflow_dispatch" trigger.

The workflow is the file name inside .forgejo/workflows (or .github/workflows),
for example ci.yml. Forgejo cannot list workflows, so the name is checked by
the server only. Without --ref the default branch of the repository is used.

  -f/--raw-field key=value  sets a workflow input.
  -F/--field key=value      the same, but "@file" reads the value from a file
                            and "@-" from standard input.
  --json                    reads all inputs as one JSON object of strings
                            from standard input.`,
		Example: `  fjo workflow run ci.yml
  fjo workflow run ci.yml --ref release/1.0 -f environment=staging
  echo '{"environment":"staging"}' | fjo workflow run ci.yml --json`,
		Args: cobra.MaximumNArgs(1),
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	flags := cmd.Flags()
	flags.StringVarP(&o.ref, "ref", "r", "", "Branch or tag to run the workflow on (default: the default branch)")
	flags.StringArrayVarP(&o.rawFields, "raw-field", "f", nil, "Add a workflow input in key=value format")
	flags.StringArrayVarP(&o.fields, "field", "F", nil, "Add a workflow input in key=value format; @file and @- read the value")
	flags.BoolVar(&o.jsonInputs, "json", false, "Read the workflow inputs as a JSON object from standard input")
	cmd.RunE = func(cmd *cobra.Command, args []string) error { return o.run(cmd, f, args) }
	return cmd
}

func (o *runOptions) run(cmd *cobra.Command, f *app.Factory, args []string) error {
	ctx := cmd.Context()
	if o.jsonInputs && (len(o.rawFields) > 0 || len(o.fields) > 0) {
		return fjoerr.Usage("--json cannot be combined with -f or -F")
	}
	file, err := workflowFile(f, args)
	if err != nil {
		return err
	}
	inputs, err := o.inputs(f)
	if err != nil {
		return err
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	branch := o.ref
	if branch == "" {
		repository, err := client.GetRepository(ctx, ref.Owner, ref.Name)
		if err != nil {
			return err
		}
		if branch = repository.DefaultBranch; branch == "" {
			return fjoerr.New(fjoerr.KindGeneral, "%s has no default branch", ref.FullName()).WithHint("pass --ref")
		}
	}
	dispatched, err := client.DispatchWorkflow(ctx, ref.Owner, ref.Name, file, branch, inputs)
	if err != nil {
		return dispatchError(err, file, branch)
	}
	return report(f, ref.FullName(), file, branch, dispatched)
}

func workflowFile(f *app.Factory, args []string) (string, error) {
	if len(args) > 0 {
		if strings.TrimSpace(args[0]) == "" {
			return "", fjoerr.Usage("the workflow file name is empty")
		}
		return args[0], nil
	}
	if !f.IO.CanPrompt() {
		return "", fjoerr.Usage("a workflow file name is required when not running in a terminal")
	}
	name, err := f.Prompter.Input("Workflow file name (for example ci.yml)")
	if err != nil {
		return "", err
	}
	if name = strings.TrimSpace(name); name == "" {
		return "", fjoerr.Usage("the workflow file name is empty")
	}
	return name, nil
}

func (o *runOptions) inputs(f *app.Factory) (map[string]string, error) {
	if o.jsonInputs {
		return readJSONInputs(f.IO.In)
	}
	inputs := map[string]string{}
	for _, s := range o.rawFields {
		if err := addInput(inputs, s, nil); err != nil {
			return nil, err
		}
	}
	read := func(name string) (string, error) { return o.readFieldValue(f, name) }
	for _, s := range o.fields {
		if err := addInput(inputs, s, read); err != nil {
			return nil, err
		}
	}
	return inputs, nil
}

func readJSONInputs(in io.Reader) (map[string]string, error) {
	var inputs map[string]string
	if err := json.NewDecoder(in).Decode(&inputs); err != nil {
		return nil, fjoerr.Wrap(fjoerr.KindUsage, err, "read workflow inputs from standard input").
			WithHint(`pass a JSON object of strings, for example {"environment":"staging"}`)
	}
	return inputs, nil
}

// addInput stores one key=value input. read, when set, resolves "@name"
// values.
func addInput(inputs map[string]string, field string, read func(name string) (string, error)) error {
	key, value, ok := strings.Cut(field, "=")
	if !ok || key == "" {
		return fjoerr.Usage("invalid field %q: expected key=value", field)
	}
	if _, exists := inputs[key]; exists {
		return fjoerr.Usage("workflow input %q is set more than once", key)
	}
	if name, isFile := strings.CutPrefix(value, "@"); isFile && read != nil {
		content, err := read(name)
		if err != nil {
			return err
		}
		value = content
	}
	inputs[key] = value
	return nil
}

func (o *runOptions) readFieldValue(f *app.Factory, name string) (string, error) {
	var (
		b   []byte
		err error
	)
	if name == "-" {
		if o.stdinConsumed {
			return "", fjoerr.Usage("standard input can be read only once")
		}
		o.stdinConsumed = true
		b, err = io.ReadAll(f.IO.In)
	} else {
		b, err = os.ReadFile(name) //nolint:gosec // G304: @file field values name files the user chose
	}
	if err != nil {
		return "", fjoerr.Wrap(fjoerr.KindUsage, err, "read workflow input from @%s", name)
	}
	return string(b), nil
}

func dispatchError(err error, file, branch string) error {
	var apiErr *api.APIError
	switch {
	case fjoerr.KindOf(err) == fjoerr.KindNotFound:
		return fjoerr.Wrap(fjoerr.KindNotFound, err, "cannot run %s on %s", file, branch).
			WithHint("the workflow file must exist in .forgejo/workflows on that branch or tag")
	case errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusBadRequest:
		return fjoerr.Wrap(fjoerr.KindConflict, err, "Forgejo rejected the run of %s on %s", file, branch).
			WithHint("the branch or tag must exist and the inputs must be ones the workflow declares")
	}
	return err
}

func report(f *app.Factory, repo, file, branch string, run *api.DispatchedRun) error {
	if run == nil {
		_, err := fmt.Fprintf(f.IO.ErrOut, "Triggered %s on %s in %s\n", file, branch, repo)
		return err
	}
	_, err := fmt.Fprintf(f.IO.ErrOut, "Triggered %s on %s in %s (run number %d)\n", file, branch, repo, run.RunNumber)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f.IO.Out, run.ID)
	return err
}
