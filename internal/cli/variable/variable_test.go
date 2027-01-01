package variable_test

import (
	"context"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/build"
	"github.com/maymeow/fjo/internal/cli"
	variablecmd "github.com/maymeow/fjo/internal/cli/variable"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/iostreams"
)

func TestVariableProjectionView(t *testing.T) {
	got := variablecmd.NewView(api.ActionVariable{Name: "TOKEN\n\x1b[2J", Data: "first\n\x1b[2J\tsecond"})
	if got.Name != "TOKEN ^[[2J" {
		t.Errorf("name = %q, want %q", got.Name, "TOKEN ^[[2J")
	}
	if got.Value != "first\n^[[2J\tsecond" {
		t.Errorf("value = %q, want sanitized multiline value %q", got.Value, "first\n^[[2J\tsecond")
	}
}

func TestRootIncludesVariable(t *testing.T) {
	ios, _, out, errOut := iostreams.Test()
	env := map[string]string{
		"FJO_CONFIG_DIR": t.TempDir(),
		"TERM":           "dumb",
	}
	getenv := func(k string) string { return env[k] }
	ios.SetGetenv(getenv)
	f := app.New(ios, getenv, build.Info{Version: "1.0.0", Platform: "test/test"})

	code := cli.Run(context.Background(), f, []string{"variable", "--help"})
	if code != fjoerr.ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Work with repository Actions variables") {
		t.Errorf("variable help missing from root command:\n%s", out.String())
	}
}
