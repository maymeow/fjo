package a

import (
	"fmt"
	"io"
	"strings"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/output"
)

func label(s string) string { return s }

func bad(w io.Writer, r *api.Repository, u *api.User, c *api.Client) {
	fmt.Fprintln(w, r.FullName)                         // want `unsanitized server string Repository\.FullName written to output`
	fmt.Fprintf(w, "%s\n", strings.Join(r.Topics, ",")) // want `unsanitized server string Repository\.Topics written to output`
	fmt.Fprintf(w, "%s\n", label(u.Login))              // want `unsanitized server string User\.Login written to output`
	_, _ = io.WriteString(w, r.Description)             // want `unsanitized server string Repository\.Description written to output`
	fmt.Fprintf(w, "%s\n", r.Parent.FullName)           // want `unsanitized server string Repository\.FullName written to output`

	version, _ := c.ServerVersion()
	fmt.Fprintf(w, "Forgejo %s\n", version) // want `unsanitized server string version \(from api\.Client\.ServerVersion\) written to output`

	name := r.FullName
	fmt.Fprintln(w, name) // want `unsanitized server string name \(from Repository\.FullName\) written to output`

	msg := fmt.Sprintf("forked %s", r.FullName)
	_, _ = io.WriteString(w, msg) // want `unsanitized server string msg \(from Repository\.FullName\) written to output`

	ver2, _ := c.ServerVersion()
	if true {
		ver2 = output.Sanitize(ver2)
	}
	fmt.Fprintln(w, ver2) // want `unsanitized server string ver2 \(from api\.Client\.ServerVersion\) written to output`

	mixed := fmt.Sprintf("%s by %s", cmdutil.OneLine(r.FullName), u.Login)
	_, _ = io.WriteString(w, mixed) // want `unsanitized server string mixed \(from User\.Login\) written to output`

	topics := strings.Join(r.Topics, ", ")
	fmt.Fprintln(w, topics) // want `unsanitized server string topics \(from Repository\.Topics\) written to output`

	var declared = r.FullName
	fmt.Fprintln(w, declared) // want `unsanitized server string declared \(from Repository\.FullName\) written to output`

	for _, topic := range r.Topics {
		fmt.Fprintln(w, topic) // want `unsanitized server string topic \(from Repository\.Topics\) written to output`
	}

	// A hand-rolled confirmation must still sanitize; ReportAction is the fix.
	fmt.Fprintf(w, "✓ Created %s\n", r.FullName) // want `unsanitized server string Repository\.FullName written to output`
}

func good(w io.Writer, r *api.Repository, u *api.User, c *api.Client) {
	fmt.Fprintln(w, cmdutil.OneLine(r.FullName))
	fmt.Fprintf(w, "%s\n", output.Sanitize(r.Description))
	fmt.Fprintf(w, "%s\n", cmdutil.OneLine(label(u.Login)))
	fmt.Fprintf(w, "%t\n", c.HasFeature())
	fmt.Fprintf(w, "%d %d %s\n", r.Stars, len(r.Topics), r.UpdatedAt.Format("2006-01-02"))

	version, _ := c.ServerVersion()
	fmt.Fprintf(w, "Forgejo %s\n", cmdutil.OneLine(version))

	name := cmdutil.OneLine(r.FullName)
	fmt.Fprintln(w, name)

	msg := fmt.Sprintf("forked %s", cmdutil.OneLine(r.FullName))
	_, _ = io.WriteString(w, msg)

	var declared = cmdutil.OneLine(r.FullName)
	fmt.Fprintln(w, declared)

	for _, topic := range r.Topics {
		fmt.Fprintln(w, cmdutil.OneLine(topic))
	}

	// ReportAction sanitizes name itself (cmdutil.OneLine).
	cmdutil.ReportAction(nil, "Created repository", r.FullName)
}
