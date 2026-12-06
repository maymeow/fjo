package repo

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

type viewOptions struct {
	repo    string
	web     bool
	branch  string
	noPager bool
	json    *output.JSONFlags
}

func newViewCmd(f *app.Factory) *cobra.Command {
	var o viewOptions
	cmd := &cobra.Command{
		Use:   "view [<repository>]",
		Short: "View a repository",
		Long: `Display the description and basic information of a Forgejo repository.

Without an argument the repository of the current directory is shown.`,
		Example: `  fjo repo view
  fjo repo view my-org/my-project
  fjo repo view git.example.com/my-org/my-project --web`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runView(cmd.Context(), f, o, args)
		},
	}
	cmd.Flags().BoolVarP(&o.web, "web", "w", false, "Open the repository in the browser")
	cmd.Flags().StringVarP(&o.branch, "branch", "b", "", "Show the given branch (with --web)")
	cmd.Flags().BoolVar(&o.noPager, "no-pager", false, "Disable the pager")
	o.json = output.AddJSONFlags(cmd, output.RepositoryFields)
	cmdutil.AddRepoFlag(cmd, &o.repo)
	return cmd
}

func runView(ctx context.Context, f *app.Factory, o viewOptions, args []string) error {
	ref, err := repoArgWithFlag(ctx, f, o.repo, args)
	if err != nil {
		return err
	}
	if o.branch != "" && !o.web {
		return fjoerr.Usage("--branch requires --web")
	}
	if o.web {
		path := []string{}
		if o.branch != "" {
			path = append(path, "src", "branch", url.PathEscape(o.branch))
		}
		return cmdutil.OpenBrowser(f, webURL(f, ref, path...))
	}

	client, _, err := f.ClientFor(ref.Host)
	if err != nil {
		return err
	}
	repo, err := client.GetRepository(ctx, ref.Owner, ref.Name)
	if err != nil {
		if fjoerr.KindOf(err) == fjoerr.KindNotFound {
			return fjoerr.New(fjoerr.KindNotFound, "repository %s not found", ref).
				WithHint("check the name and that your account can access it")
		}
		return err
	}
	if o.json.Changed() {
		return o.json.Write(ctx, f.IO.Out, output.NewRepository(repo), output.WriteOptions{
			TTY:   f.IO.IsStdoutTTY(),
			Color: f.IO.ColorEnabled(),
			Width: f.IO.TerminalWidth(),
		})
	}
	tty := f.IO.IsStdoutTTY()
	safe := sanitizeRepo(repo)
	write := func(w io.Writer) error {
		if tty {
			printRepoTTY(w, safe)
		} else {
			printRepoRaw(w, safe)
		}
		return nil
	}
	pager := output.ResolvePager(f.Getenv, configPager(f))
	return pager.Run(ctx, f.IO.Out, f.IO.ErrOut, output.PagerOptions{Disabled: o.noPager}, write)
}

// repoView holds sanitized repository fields safe for terminal and line-based
// output. Keeping it distinct from *api.Repository ensures printRepoTTY and
// printRepoRaw cannot be called with unsanitized API data.
type repoView struct {
	fullName       string
	description    string
	visibility     string
	parentFullName string
	fork           bool
	mirror         bool
	template       bool
	archived       bool
	empty          bool
	defaultBranch  string
	language       string
	topics         []string
	stars          int
	forks          int
	openIssues     int
	openPulls      int
	website        string
	updatedAt      time.Time
	htmlURL        string
	cloneURL       string
	sshURL         string
}

func visibility(r *api.Repository) string {
	switch {
	case r.Private:
		return "private"
	case r.Internal:
		return "internal"
	}
	return "public"
}

func printRepoTTY(w io.Writer, r repoView) {
	fmt.Fprintln(w, r.fullName)
	if r.description != "" {
		fmt.Fprintln(w, r.description)
	} else {
		fmt.Fprintln(w, "No description provided")
	}
	fmt.Fprintln(w)

	tags := []string{capitalize(r.visibility)}
	if r.fork && r.parentFullName != "" {
		tags = append(tags, "Fork of "+r.parentFullName)
	} else if r.fork {
		tags = append(tags, "Fork")
	}
	if r.mirror {
		tags = append(tags, "Mirror")
	}
	if r.template {
		tags = append(tags, "Template")
	}
	if r.archived {
		tags = append(tags, "Archived")
	}
	if r.empty {
		tags = append(tags, "Empty")
	}
	fmt.Fprintf(w, "  %s\n", strings.Join(tags, " · "))
	if r.defaultBranch != "" {
		fmt.Fprintf(w, "  Default branch: %s\n", r.defaultBranch)
	}
	if r.language != "" {
		fmt.Fprintf(w, "  Language: %s\n", r.language)
	}
	if len(r.topics) > 0 {
		fmt.Fprintf(w, "  Topics: %s\n", strings.Join(r.topics, ", "))
	}
	fmt.Fprintf(w, "  %d stars · %d forks · %d open issues · %d open pull requests\n",
		r.stars, r.forks, r.openIssues, r.openPulls)
	if r.website != "" {
		fmt.Fprintf(w, "  Website: %s\n", r.website)
	}
	if !r.updatedAt.IsZero() {
		fmt.Fprintf(w, "  Updated: %s\n", r.updatedAt.Format("2006-01-02"))
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "View this repository on Forgejo: %s\n", r.htmlURL)
}

// sanitizeRepo copies r into a repoView whose server-provided text cannot
// inject terminal escape sequences or break the one-line "key:\tvalue" format.
func sanitizeRepo(r *api.Repository) repoView {
	v := repoView{
		fullName:      cmdutil.OneLine(r.FullName),
		description:   cmdutil.OneLine(r.Description),
		visibility:    visibility(r),
		fork:          r.Fork,
		mirror:        r.Mirror,
		template:      r.Template,
		archived:      r.Archived,
		empty:         r.Empty,
		defaultBranch: cmdutil.OneLine(r.DefaultBranch),
		language:      cmdutil.OneLine(r.Language),
		topics:        make([]string, len(r.Topics)),
		stars:         r.Stars,
		forks:         r.Forks,
		openIssues:    r.OpenIssues,
		openPulls:     r.OpenPulls,
		website:       cmdutil.OneLine(r.Website),
		updatedAt:     r.UpdatedAt,
		htmlURL:       cmdutil.OneLine(r.HTMLURL),
		cloneURL:      cmdutil.OneLine(r.CloneURL),
		sshURL:        cmdutil.OneLine(r.SSHURL),
	}
	for i, t := range r.Topics {
		v.topics[i] = cmdutil.OneLine(t)
	}
	if r.Parent != nil {
		v.parentFullName = cmdutil.OneLine(r.Parent.FullName)
	}
	return v
}

// printRepoRaw prints stable "key:\tvalue" lines for scripts (gh style).
func printRepoRaw(w io.Writer, r repoView) {
	for _, kv := range [][2]string{
		{"name", r.fullName},
		{"description", r.description},
		{"visibility", r.visibility},
		{"default_branch", r.defaultBranch},
		{"fork", fmt.Sprint(r.fork)},
		{"parent", r.parentFullName},
		{"mirror", fmt.Sprint(r.mirror)},
		{"archived", fmt.Sprint(r.archived)},
		{"stars", fmt.Sprint(r.stars)},
		{"forks", fmt.Sprint(r.forks)},
		{"open_issues", fmt.Sprint(r.openIssues)},
		{"open_pull_requests", fmt.Sprint(r.openPulls)},
		{"url", r.htmlURL},
		{"clone_url", r.cloneURL},
		{"ssh_url", r.sshURL},
	} {
		fmt.Fprintf(w, "%s:\t%s\n", kv[0], kv[1])
	}
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
