package cmdutil

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/reporef"
)

func TestAddHostnameFlag(t *testing.T) {
	var short, long string
	shortCmd := &cobra.Command{Use: "short"}
	AddHostnameFlag(shortCmd, &short, true)
	longCmd := &cobra.Command{Use: "long"}
	AddHostnameFlag(longCmd, &long, false)

	if f := shortCmd.Flags().ShorthandLookup("h"); f == nil || f.Name != "hostname" {
		t.Error("-h should be a shorthand for --hostname")
	}
	if f := shortCmd.Flags().Lookup("help"); f == nil {
		t.Error("--help should be defined to avoid the -h clash")
	}
	if f := longCmd.Flags().ShorthandLookup("h"); f != nil {
		t.Errorf("-h should not be defined on %s", longCmd.Name())
	}
	host := shortCmd.Flags().Lookup("host")
	if host == nil || !host.Hidden {
		t.Error("--host should exist as a hidden alias")
	}

	if err := shortCmd.Flags().Parse([]string{"-h", "git.example.com"}); err != nil {
		t.Fatalf("parse -h: %v", err)
	}
	if short != "git.example.com" {
		t.Errorf("short value = %q", short)
	}
	if err := longCmd.Flags().Parse([]string{"--host", "codeberg.org"}); err != nil {
		t.Fatalf("parse --host: %v", err)
	}
	if long != "codeberg.org" {
		t.Errorf("long value = %q", long)
	}
}

func TestResolveMilestoneID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"id":7,"title":"v1.0"},{"id":9,"title":"7"}]`)
	}))
	defer srv.Close()

	client, err := api.New(api.Options{BaseURL: srv.URL + "/api/v1", Token: "token"})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	ref := reporef.Ref{Owner: "alice", Name: "demo"}

	id, err := ResolveMilestoneID(context.Background(), client, ref, "v1.0")
	if err != nil || id != 7 {
		t.Fatalf("ResolveMilestoneID(v1.0) = (%d, %v), want (7, nil)", id, err)
	}
	// Title match takes precedence over numeric ID match.
	id, err = ResolveMilestoneID(context.Background(), client, ref, "7")
	if err != nil || id != 9 {
		t.Fatalf("ResolveMilestoneID(7) = (%d, %v), want (9, nil)", id, err)
	}
	id, err = ResolveMilestoneID(context.Background(), client, ref, "9")
	if err != nil || id != 9 {
		t.Fatalf("ResolveMilestoneID(9) = (%d, %v), want (9, nil)", id, err)
	}
	if _, err := ResolveMilestoneID(context.Background(), client, ref, "missing"); err == nil {
		t.Fatal("expected error for unknown milestone")
	}
}

func TestResolveUserLogins(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"login":"alice"}`)
	}))
	defer srv.Close()

	client, err := api.New(api.Options{BaseURL: srv.URL + "/api/v1", Token: "token"})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	got, err := ResolveUserLogins(context.Background(), client, "assignee", []string{" @me ", "bob"})
	if err != nil {
		t.Fatalf("ResolveUserLogins error: %v", err)
	}
	want := []string{"alice", "bob"}
	if !slices.Equal(got, want) {
		t.Fatalf("ResolveUserLogins = %v, want %v", got, want)
	}
	_, err = ResolveUserLogins(context.Background(), client, "assignee", []string{"   "})
	if err == nil {
		t.Fatal("expected error for blank login")
	}
	if got := err.Error(); !strings.Contains(got, "assignee cannot be empty") {
		t.Fatalf("blank assignee error = %q, want assignee cannot be empty", got)
	}
	_, err = ResolveUserLogins(context.Background(), client, "reviewer", []string{""})
	if err == nil {
		t.Fatal("expected error for blank reviewer")
	}
	if got := err.Error(); !strings.Contains(got, "reviewer cannot be empty") {
		t.Fatalf("blank reviewer error = %q, want reviewer cannot be empty", got)
	}
}
