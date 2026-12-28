package cmdutil_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/build"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/iostreams"
	"github.com/maymeow/fjo/internal/logging"
	"github.com/maymeow/fjo/internal/prompt"
)

// fakeSecretPrompter answers Password with a fixed value and records every
// message it was asked, so tests can prove a prompt did or did not happen.
type fakeSecretPrompter struct {
	password string
	err      error
	asked    []string
}

var _ prompt.Prompter = (*fakeSecretPrompter)(nil)

func (p *fakeSecretPrompter) Input(string) (string, error) { return "", nil }

func (p *fakeSecretPrompter) Select(string, []string) (int, error) { return 0, nil }

func (p *fakeSecretPrompter) Password(message string) (string, error) {
	p.asked = append(p.asked, message)
	return p.password, p.err
}

func newSecretFactory(ios *iostreams.IOStreams) *app.Factory {
	return app.New(ios, func(string) string { return "" }, build.Info{})
}

func writeSecretFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertSecretRedacted(t *testing.T, f *app.Factory, value string) {
	t.Helper()
	got := f.Redactor.String("debug: value " + value + " accepted")
	if strings.Contains(got, value) || !strings.Contains(got, logging.Redacted) {
		t.Errorf("accepted secret is not registered with the redactor: %q", got)
	}
}

func assertSecretNotRedacted(t *testing.T, f *app.Factory, value string) {
	t.Helper()
	if got := f.Redactor.String("debug: value " + value + " accepted"); !strings.Contains(got, value) {
		t.Errorf("rejected value must not be registered with the redactor: %q", got)
	}
}

func TestReadSecretFromFile(t *testing.T) {
	for name, tc := range map[string]struct{ content, want string }{
		"plain":                {"s3cr3t-value", "s3cr3t-value"},
		"trailing LF":          {"s3cr3t-value\n", "s3cr3t-value"},
		"trailing CRLF":        {"s3cr3t-value\r\n", "s3cr3t-value"},
		"trailing blank lines": {"s3cr3t-value\n\n", "s3cr3t-value"},
		"inner newline kept":   {"s3cr3t\nvalue\n", "s3cr3t\nvalue"},
		"spaces kept":          {"  s3cr3t-value  \n", "  s3cr3t-value  "},
	} {
		t.Run(name, func(t *testing.T) {
			ios, _, _, _ := iostreams.Test()
			f := newSecretFactory(ios)
			got, err := cmdutil.ReadSecret(f, cmdutil.SecretSource{File: writeSecretFile(t, tc.content)}, "webhook secret")
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
			assertSecretRedacted(t, f, tc.want)
		})
	}
}

func TestReadSecretFromStdin(t *testing.T) {
	for name, src := range map[string]cmdutil.SecretSource{
		"dash":    {File: "-"},
		"no file": {},
	} {
		t.Run(name, func(t *testing.T) {
			ios, stdin, _, _ := iostreams.Test()
			stdin.WriteString("piped-secret-123\r\n")
			f := newSecretFactory(ios)
			got, err := cmdutil.ReadSecret(f, src, "webhook secret")
			if err != nil || got != "piped-secret-123" {
				t.Fatalf("got %q, %v; want %q", got, err, "piped-secret-123")
			}
			assertSecretRedacted(t, f, "piped-secret-123")
		})
	}
}

func TestReadSecretPrompt(t *testing.T) {
	for name, src := range map[string]cmdutil.SecretSource{
		"explicit":         {Prompt: true},
		"default on a TTY": {},
	} {
		t.Run(name, func(t *testing.T) {
			ios, _, _, _ := iostreams.Test()
			ios.SetTTY(true, true, true)
			f := newSecretFactory(ios)
			p := &fakeSecretPrompter{password: "prompt-secret-456\n"}
			f.Prompter = p
			got, err := cmdutil.ReadSecret(f, src, "webhook secret")
			if err != nil || got != "prompt-secret-456" {
				t.Fatalf("got %q, %v; want %q", got, err, "prompt-secret-456")
			}
			if len(p.asked) != 1 || p.asked[0] != "Enter the webhook secret:" {
				t.Fatalf("prompt messages = %q; want one hidden prompt naming the value", p.asked)
			}
			assertSecretRedacted(t, f, "prompt-secret-456")
		})
	}
}

func TestReadSecretPromptError(t *testing.T) {
	ios, _, _, _ := iostreams.Test()
	ios.SetTTY(true, true, true)
	f := newSecretFactory(ios)
	boom := errors.New("prompt failed")
	f.Prompter = &fakeSecretPrompter{err: boom}
	if _, err := cmdutil.ReadSecret(f, cmdutil.SecretSource{Prompt: true}, "webhook secret"); !errors.Is(err, boom) {
		t.Fatalf("err = %v; want the prompt error", err)
	}
}

func TestReadSecretPromptEmpty(t *testing.T) {
	ios, _, _, _ := iostreams.Test()
	ios.SetTTY(true, true, true)
	f := newSecretFactory(ios)
	f.Prompter = &fakeSecretPrompter{password: "\r\n"}
	got, err := cmdutil.ReadSecret(f, cmdutil.SecretSource{Prompt: true}, "webhook secret")
	if got != "" || fjoerr.ExitCodeOf(err) != fjoerr.ExitUsage {
		t.Fatalf("got %q, %v; want exit 10", got, err)
	}
}

func TestReadSecretPromptRefusedWithoutTTY(t *testing.T) {
	for name, tc := range map[string]struct {
		stdinTTY, stdoutTTY bool
		disablePrompt       bool
		src                 cmdutil.SecretSource
	}{
		"no terminal":     {src: cmdutil.SecretSource{Prompt: true}},
		"stdout piped":    {stdinTTY: true, src: cmdutil.SecretSource{Prompt: true}},
		"default source":  {stdinTTY: true, src: cmdutil.SecretSource{}},
		"prompt disabled": {stdinTTY: true, stdoutTTY: true, disablePrompt: true, src: cmdutil.SecretSource{Prompt: true}},
	} {
		t.Run(name, func(t *testing.T) {
			ios, _, _, _ := iostreams.Test()
			ios.SetTTY(tc.stdinTTY, tc.stdoutTTY, tc.stdoutTTY)
			if tc.disablePrompt {
				ios.SetGetenv(func(key string) string {
					if key == "FJO_PROMPT_DISABLED" {
						return "1"
					}
					return ""
				})
			}
			f := newSecretFactory(ios)
			p := &fakeSecretPrompter{password: "prompt-secret-456"}
			f.Prompter = p
			got, err := cmdutil.ReadSecret(f, tc.src, "webhook secret")
			if got != "" || fjoerr.ExitCodeOf(err) != fjoerr.ExitUsage {
				t.Fatalf("got %q, %v; want exit 10", got, err)
			}
			if len(p.asked) != 0 {
				t.Fatalf("prompter was called despite the refusal: %q", p.asked)
			}
		})
	}
}

func TestReadSecretDashOnTTY(t *testing.T) {
	ios, stdin, _, _ := iostreams.Test()
	ios.SetTTY(true, true, true)
	stdin.WriteString("piped-secret-123\n")
	f := newSecretFactory(ios)
	got, err := cmdutil.ReadSecret(f, cmdutil.SecretSource{File: "-"}, "webhook secret")
	if got != "" || fjoerr.ExitCodeOf(err) != fjoerr.ExitUsage {
		t.Fatalf("got %q, %v; want exit 10", got, err)
	}
	if !strings.Contains(err.Error(), "terminal") {
		t.Fatalf("error should name the terminal problem: %v", err)
	}
	assertSecretNotRedacted(t, f, "piped-secret-123")
}

func TestReadSecretRejectsEmpty(t *testing.T) {
	for name, tc := range map[string]struct {
		src   cmdutil.SecretSource
		stdin string
	}{
		"empty file":    {src: cmdutil.SecretSource{File: writeSecretFile(t, "")}},
		"newline file":  {src: cmdutil.SecretSource{File: writeSecretFile(t, "\r\n")}},
		"empty stdin":   {src: cmdutil.SecretSource{File: "-"}},
		"newline stdin": {src: cmdutil.SecretSource{}, stdin: "\n"},
	} {
		t.Run(name, func(t *testing.T) {
			ios, in, _, _ := iostreams.Test()
			in.WriteString(tc.stdin)
			f := newSecretFactory(ios)
			got, err := cmdutil.ReadSecret(f, tc.src, "webhook secret")
			if got != "" || fjoerr.ExitCodeOf(err) != fjoerr.ExitUsage {
				t.Fatalf("got %q, %v; want exit 10", got, err)
			}
			if !strings.Contains(err.Error(), "empty") {
				t.Fatalf("error should say the value is empty: %v", err)
			}
		})
	}
}

func TestReadSecretSizeCap(t *testing.T) {
	const maxBytes = 64 << 10
	exact := strings.Repeat("y", maxBytes)
	over := strings.Repeat("q", maxBytes+1)
	for name, tc := range map[string]struct {
		src     cmdutil.SecretSource
		stdin   string
		want    string
		wantErr bool
	}{
		"exact file":          {src: cmdutil.SecretSource{File: writeSecretFile(t, exact)}, want: exact},
		"exact file + LF":     {src: cmdutil.SecretSource{File: writeSecretFile(t, exact+"\n")}, wantErr: true},
		"over file":           {src: cmdutil.SecretSource{File: writeSecretFile(t, over)}, wantErr: true},
		"over file + LF":      {src: cmdutil.SecretSource{File: writeSecretFile(t, over+"\n")}, wantErr: true},
		"exact stdin CRLF":    {src: cmdutil.SecretSource{File: "-"}, stdin: exact + "\r\n", wantErr: true},
		"over stdin":          {src: cmdutil.SecretSource{File: "-"}, stdin: over, wantErr: true},
		"over default stdin":  {src: cmdutil.SecretSource{}, stdin: over, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			ios, in, _, _ := iostreams.Test()
			in.WriteString(tc.stdin)
			f := newSecretFactory(ios)
			got, err := cmdutil.ReadSecret(f, tc.src, "webhook secret")
			if tc.wantErr {
				if got != "" || fjoerr.ExitCodeOf(err) != fjoerr.ExitUsage {
					t.Fatalf("got %q, %v; want exit 10", got, err)
				}
				if !strings.Contains(err.Error(), "larger than 64 KiB") {
					t.Fatalf("error should name the size cap: %v", err)
				}
				if strings.Contains(err.Error(), strings.Repeat("q", 100)) {
					t.Fatal("error message must not contain the secret value")
				}
				assertSecretNotRedacted(t, f, over)
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %d bytes, %v; want %d bytes", len(got), err, len(tc.want))
			}
			assertSecretRedacted(t, f, tc.want)
		})
	}
}

func TestReadSecretSourceConflicts(t *testing.T) {
	path := writeSecretFile(t, "conflict-secret-1")
	for name, tc := range map[string]struct {
		src          cmdutil.SecretSource
		unregistered string
	}{
		"file and prompt":  {src: cmdutil.SecretSource{File: path, Prompt: true}, unregistered: "conflict-secret-1"},
		"stdin and prompt": {src: cmdutil.SecretSource{File: "-", Prompt: true}},
	} {
		t.Run(name, func(t *testing.T) {
			ios, _, _, _ := iostreams.Test()
			f := newSecretFactory(ios)
			got, err := cmdutil.ReadSecret(f, tc.src, "webhook secret")
			if got != "" || fjoerr.ExitCodeOf(err) != fjoerr.ExitUsage {
				t.Fatalf("got %q, %v; want exit 10", got, err)
			}
			if tc.unregistered != "" {
				assertSecretNotRedacted(t, f, tc.unregistered)
			}
		})
	}
}

func TestReadSecretFileOpenError(t *testing.T) {
	ios, _, _, _ := iostreams.Test()
	f := newSecretFactory(ios)
	missing := filepath.Join(t.TempDir(), "missing-secret")
	got, err := cmdutil.ReadSecret(f, cmdutil.SecretSource{File: missing}, "webhook secret")
	if got != "" || fjoerr.KindOf(err) != fjoerr.KindGeneral {
		t.Fatalf("got %q, %v; want a general error", got, err)
	}
	if fjoerr.ExitCodeOf(err) != fjoerr.ExitError {
		t.Fatalf("exit code = %d; want %d", fjoerr.ExitCodeOf(err), fjoerr.ExitError)
	}
}

func TestReadSecretRegistersWithRedactor(t *testing.T) {
	ios, stdin, _, _ := iostreams.Test()
	stdin.WriteString("register-me-789\n")
	f := newSecretFactory(ios)
	value, err := cmdutil.ReadSecret(f, cmdutil.SecretSource{File: "-"}, "webhook secret")
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Redactor.String("debug: read " + value + " from standard input"); strings.Contains(got, value) {
		t.Fatalf("debug output would leak the secret: %q", got)
	}

	big := strings.Repeat("z", 64<<10+1)
	ios2, stdin2, _, _ := iostreams.Test()
	stdin2.WriteString(big)
	f2 := newSecretFactory(ios2)
	if _, err := cmdutil.ReadSecret(f2, cmdutil.SecretSource{File: "-"}, "webhook secret"); fjoerr.ExitCodeOf(err) != fjoerr.ExitUsage {
		t.Fatalf("err = %v; want exit 10", err)
	}
	if got := f2.Redactor.String("debug: read " + big); !strings.Contains(got, big) {
		t.Fatal("rejected value must not be registered with the redactor")
	}
}

func TestSecretSourceReadsStdin(t *testing.T) {
	for name, tc := range map[string]struct {
		tty  bool
		src  cmdutil.SecretSource
		want bool
	}{
		"no file, piped":     {src: cmdutil.SecretSource{}, want: true},
		"no file, terminal":  {tty: true, src: cmdutil.SecretSource{}, want: false},
		"dash, piped":        {src: cmdutil.SecretSource{File: "-"}, want: true},
		"dash, terminal":     {tty: true, src: cmdutil.SecretSource{File: "-"}, want: true},
		"file":               {src: cmdutil.SecretSource{File: "some-path"}, want: false},
		"prompt":             {src: cmdutil.SecretSource{Prompt: true}, want: false},
		"prompt on terminal": {tty: true, src: cmdutil.SecretSource{Prompt: true}, want: false},
	} {
		t.Run(name, func(t *testing.T) {
			ios, _, _, _ := iostreams.Test()
			ios.SetTTY(tc.tty, tc.tty, tc.tty)
			f := newSecretFactory(ios)
			if got := tc.src.ReadsStdin(f); got != tc.want {
				t.Errorf("ReadsStdin = %t; want %t", got, tc.want)
			}
		})
	}
}

func TestCheckSecretSources(t *testing.T) {
	dash := cmdutil.SecretSource{File: "-"}
	file := cmdutil.SecretSource{File: "some-path"}
	def := cmdutil.SecretSource{}
	promptSrc := cmdutil.SecretSource{Prompt: true}
	for name, tc := range map[string]struct {
		tty     bool
		sources []cmdutil.SecretSource
		wantErr bool
	}{
		"none":                      {sources: nil},
		"one dash":                  {sources: []cmdutil.SecretSource{dash}},
		"two dashes":                {sources: []cmdutil.SecretSource{dash, dash}, wantErr: true},
		"dash and file":             {sources: []cmdutil.SecretSource{dash, file}},
		"two defaults piped":        {sources: []cmdutil.SecretSource{def, def}, wantErr: true},
		"dash and default piped":    {sources: []cmdutil.SecretSource{dash, def}, wantErr: true},
		"default and file piped":    {sources: []cmdutil.SecretSource{def, file}},
		"two defaults on a TTY":     {tty: true, sources: []cmdutil.SecretSource{def, def}},
		"two dashes on a TTY":       {tty: true, sources: []cmdutil.SecretSource{dash, dash}, wantErr: true},
		"dash and default on a TTY": {tty: true, sources: []cmdutil.SecretSource{dash, def}},
		"two prompts":               {sources: []cmdutil.SecretSource{promptSrc, promptSrc}},
		"prompt and dash":           {sources: []cmdutil.SecretSource{promptSrc, dash}},
	} {
		t.Run(name, func(t *testing.T) {
			ios, _, _, _ := iostreams.Test()
			ios.SetTTY(tc.tty, tc.tty, tc.tty)
			f := newSecretFactory(ios)
			err := cmdutil.CheckSecretSources(f, tc.sources...)
			if tc.wantErr && fjoerr.ExitCodeOf(err) != fjoerr.ExitUsage {
				t.Fatalf("err = %v; want exit 10", err)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("err = %v; want nil", err)
			}
		})
	}
}
