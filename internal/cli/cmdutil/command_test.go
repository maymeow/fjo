package cmdutil

import (
	"strings"
	"testing"
	"time"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/build"
	"github.com/maymeow/fjo/internal/iostreams"
)

func TestCheckLimit(t *testing.T) {
	if err := CheckLimit(0); err == nil || !strings.Contains(err.Error(), "invalid --limit 0") {
		t.Fatalf("CheckLimit(0) = %v", err)
	}
	if err := CheckLimit(1); err != nil {
		t.Fatalf("CheckLimit(1) = %v", err)
	}
}

func TestRequireNames(t *testing.T) {
	if err := RequireNames("user", "  "); err == nil || !strings.Contains(err.Error(), "user name must not be empty") {
		t.Fatalf("RequireNames empty user = %v", err)
	}
	if err := RequireNames("organization", "acme", "team", "devs"); err != nil {
		t.Fatalf("RequireNames ok = %v", err)
	}
	if err := RequireNames("organization", "acme", "team", " "); err == nil || !strings.Contains(err.Error(), "team name must not be empty") {
		t.Fatalf("RequireNames empty second pair = %v", err)
	}
}

func TestTableTime(t *testing.T) {
	ts := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	if got := TableTime(nil, true); got != "" {
		t.Fatalf("nil = %q", got)
	}
	if got := TableTime(&ts, false); got != "2024-06-15T12:00:00Z" {
		t.Fatalf("non-TTY = %q", got)
	}
	if got := TableTime(&ts, true); got == "" || got == "2024-06-15T12:00:00Z" {
		t.Fatalf("TTY should be relative, got %q", got)
	}
}

func TestOneLine(t *testing.T) {
	for in, want := range map[string]string{
		"  two\twords\n":       "two words",
		"title\x1b]52;c;x\x07": "title^[]52;c;x^G",
		"":                     "",
	} {
		if got := OneLine(in); got != want {
			t.Errorf("OneLine(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReportActionSanitizesAndSkipsNonTTY(t *testing.T) {
	streams, _, _, errOut := iostreams.Test()
	f := app.New(streams, func(string) string { return "" }, build.Info{})

	ReportAction(f, "Created", "org/\x1b]52;c;x\x07name")
	if errOut.Len() != 0 {
		t.Fatalf("printed on a non-TTY: %q", errOut.String())
	}

	streams.SetTTY(false, false, true)
	ReportAction(f, "Created", "org/\x1b]52;c;x\x07name")
	got := errOut.String()
	if !strings.Contains(got, "✓ Created ") || strings.Contains(got, "\x1b") || !strings.Contains(got, "^[]52;c;x^G") {
		t.Fatalf("unsanitized or missing confirmation: %q", got)
	}
}
