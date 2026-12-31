package secret_test

import (
	"context"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/build"
	"github.com/maymeow/fjo/internal/cli"
	secretcmd "github.com/maymeow/fjo/internal/cli/secret"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/iostreams"
)

func TestSecretProjectionView(t *testing.T) {
	got := secretcmd.NewView(api.Secret{Name: "TOKEN\n\x1b[2J"})
	if got.Name != "TOKEN ^[[2J" {
		t.Errorf("name = %q, want %q", got.Name, "TOKEN ^[[2J")
	}
}

func TestRootIncludesSecret(t *testing.T) {
	ios, _, out, errOut := iostreams.Test()
	env := map[string]string{
		"FJO_CONFIG_DIR": t.TempDir(),
		"TERM":           "dumb",
	}
	getenv := func(k string) string { return env[k] }
	ios.SetGetenv(getenv)
	f := app.New(ios, getenv, build.Info{Version: "1.0.0", Platform: "test/test"})

	code := cli.Run(context.Background(), f, []string{"secret", "--help"})
	if code != fjoerr.ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Work with repository Actions secrets") {
		t.Errorf("secret help missing from root command:\n%s", out.String())
	}
}
