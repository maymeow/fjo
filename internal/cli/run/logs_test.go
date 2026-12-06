package run_test

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

const (
	jobLogPath = apiPath + "/jobs/71/logs"
	runLogPath = runsPath + "/7/logs"
)

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, content := range files {
		part, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func logRoutes(t *testing.T, query *url.Values, archive []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case jobLogPath:
			if query != nil {
				*query = r.URL.Query()
			}
			w.Header().Set("Content-Type", "text/plain")
			io.WriteString(w, "2026-12-05T10:00:05Z compiling\n2026-12-05T10:00:06Z \x1b[31mfailed\x1b[0m \x1b]52;c;ZXZpbA==\x07\n")
		case runLogPath:
			w.Header().Set("Content-Type", "application/zip")
			w.Write(archive)
		case apiPath + "/jobs/72/logs":
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"message":"job has not been executed yet"}`)
		case runsPath + "/404/logs":
			http.NotFound(w, r)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}
}

const rawJobLog = "2026-12-05T10:00:05Z compiling\n2026-12-05T10:00:06Z \x1b[31mfailed\x1b[0m \x1b]52;c;ZXZpbA==\x07\n"

func TestLogsJobStreamsTheRawLogToAPipe(t *testing.T) {
	got := run(t, forgejo17(t, logRoutes(t, nil, nil)), false, "logs", "--job", "71")
	if got.code != 0 || got.stdout != rawJobLog || got.stderr != "" {
		t.Fatalf("%+v", got)
	}
}

func TestLogsJobNeutralisesEscapeSequencesOnATerminal(t *testing.T) {
	got := run(t, forgejo17(t, logRoutes(t, nil, nil)), true, "logs", "--job", "71")
	if got.code != 0 {
		t.Fatalf("%+v", got)
	}
	if strings.Contains(got.stdout, "\x1b]") || strings.Contains(got.stdout, "\x07") {
		t.Errorf("a terminal got an OSC sequence: %q", got.stdout)
	}
	if !strings.Contains(got.stdout, "^[]52;c;ZXZpbA==^G") || !strings.Contains(got.stdout, "compiling") {
		t.Errorf("stdout = %q", got.stdout)
	}
}

func TestLogsJobSendsTheFilters(t *testing.T) {
	var query url.Values
	got := run(t, forgejo17(t, logRoutes(t, &query, nil)), false, "logs", "--job", "71", "--step", "0", "--attempt", "2", "--grep", "Error", "-i")
	if got.code != 0 {
		t.Fatalf("%+v", got)
	}
	want := map[string]string{"step": "0", "attempt": "2", "q": "Error", "qi": "true"}
	for key, value := range want {
		if query.Get(key) != value {
			t.Errorf("query %s = %q, want %q", key, query.Get(key), value)
		}
	}
	query = nil
	run(t, forgejo17(t, logRoutes(t, &query, nil)), false, "logs", "--job", "71")
	if len(query) != 0 {
		t.Errorf("an unfiltered log was requested with %v", query)
	}
}

func TestLogsOfAJobThatHasNotRunIsNotFound(t *testing.T) {
	got := run(t, forgejo17(t, logRoutes(t, nil, nil)), false, "logs", "--job", "72")
	if got.code != fjoerr.ExitNotFound {
		t.Fatalf("%+v", got)
	}
	for _, want := range []string{"no log for job 72 in org/project", "job has not been executed yet", "fjo run jobs"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr lacks %q: %q", want, got.stderr)
		}
	}
}

func TestLogsOnForgejo15AreUnsupported(t *testing.T) {
	for _, args := range [][]string{{"logs", "--job", "71"}, {"logs", "7"}} {
		got := run(t, forgejo15(t, noRequests(t)), false, args...)
		if got.code != fjoerr.ExitUnsupported || !strings.Contains(got.stderr, "run logs needs Forgejo 17") {
			t.Errorf("%v: %+v", args, got)
		}
	}
}

func TestLogsRejectsBadFlagCombinations(t *testing.T) {
	cases := [][]string{
		{"logs", "--job", "0"},
		{"logs", "--job", "71", "7"},
		{"logs", "--job", "71", "--dir", "x"},
		{"logs", "--job", "71", "--clobber"},
		{"logs", "--job", "71", "--step", "-1"},
		{"logs", "--job", "71", "--attempt", "0"},
		{"logs", "--job", "71", "-i"},
		{"logs", "7", "--step", "1"},
		{"logs", "7", "--grep", "x"},
		{"logs", "7", "--attempt", "1"},
		{"logs", "7", "--clobber", "--skip-existing"},
		{"logs", "7", "--dir", ""},
		{"logs"},
	}
	for _, args := range cases {
		got := run(t, forgejo17(t, noRequests(t)), false, args...)
		if got.code != fjoerr.ExitUsage {
			t.Errorf("%v: %+v", args, got)
		}
	}
}

func TestLogsSavesTheRunArchiveInTheCurrentDirectory(t *testing.T) {
	archive := zipBytes(t, map[string]string{"build-71-attempt-1.log": "compiling\n"})
	t.Chdir(t.TempDir())
	got := run(t, forgejo17(t, logRoutes(t, nil, archive)), true, "logs", "7")
	if got.code != 0 || !strings.Contains(got.stderr, "Saved run-7-logs.zip") || got.stdout != "" {
		t.Fatalf("%+v", got)
	}
	saved, err := os.ReadFile("run-7-logs.zip")
	if err != nil || !bytes.Equal(saved, archive) {
		t.Fatalf("saved archive differs (err %v)", err)
	}
	again := run(t, forgejo17(t, logRoutes(t, nil, archive)), false, "logs", "7")
	if again.code != fjoerr.ExitConflict || !strings.Contains(again.stderr, "run-7-logs.zip already exists") {
		t.Fatalf("a second run must not overwrite: %+v", again)
	}
	if clobbered := run(t, forgejo17(t, logRoutes(t, nil, archive)), false, "logs", "7", "--clobber"); clobbered.code != 0 {
		t.Fatalf("%+v", clobbered)
	}
	if skipped := run(t, forgejo17(t, logRoutes(t, nil, archive)), true, "logs", "7", "--skip-existing"); skipped.code != 0 || !strings.Contains(skipped.stderr, "Skipped run-7-logs.zip") {
		t.Fatalf("%+v", skipped)
	}
	entries, err := os.ReadDir(".")
	if err != nil || len(entries) != 1 {
		t.Errorf("directory holds %v (err %v)", entries, err)
	}
}

func TestLogsUnpacksTheRunArchiveIntoADirectory(t *testing.T) {
	archive := zipBytes(t, map[string]string{
		"build-71-attempt-1.log":  "compiling\n",
		"deploy-72-attempt-1.log": "deploying\n",
	})
	dir := filepath.Join(t.TempDir(), "logs")
	got := run(t, forgejo17(t, logRoutes(t, nil, archive)), true, "logs", "7", "-D", dir)
	if got.code != 0 || !strings.Contains(got.stderr, "Unpacked 2 log files") {
		t.Fatalf("%+v", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, "deploy-72-attempt-1.log"))
	if err != nil || string(data) != "deploying\n" {
		t.Fatalf("content %q, err %v", data, err)
	}
	if again := run(t, forgejo17(t, logRoutes(t, nil, archive)), false, "logs", "7", "-D", dir); again.code != fjoerr.ExitConflict {
		t.Fatalf("%+v", again)
	}
	if again := run(t, forgejo17(t, logRoutes(t, nil, archive)), false, "logs", "7", "-D", dir, "--clobber"); again.code != 0 {
		t.Fatalf("%+v", again)
	}
}

func TestLogsRefusesAnArchiveThatEscapesTheDirectory(t *testing.T) {
	archive := zipBytes(t, map[string]string{"build-71-attempt-1.log": "fine\n", "../escaped.log": "evil\n"})
	parent := t.TempDir()
	dir := filepath.Join(parent, "logs")
	got := run(t, forgejo17(t, logRoutes(t, nil, archive)), false, "logs", "7", "-D", dir)
	if got.code != fjoerr.ExitError || !strings.Contains(got.stderr, "unsafe name") {
		t.Fatalf("%+v", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Errorf("the directory holds %v (err %v)", entries, err)
	}
	if _, err := os.Stat(filepath.Join(parent, "escaped.log")); err == nil {
		t.Error("a file escaped the directory")
	}
}

func TestLogsOfAnUnknownRunAreNotFound(t *testing.T) {
	t.Chdir(t.TempDir())
	got := run(t, forgejo17(t, logRoutes(t, nil, nil)), false, "logs", "404")
	if got.code != fjoerr.ExitNotFound || !strings.Contains(got.stderr, "no logs for run 404 in org/project") {
		t.Fatalf("%+v", got)
	}
	if entries, _ := os.ReadDir("."); len(entries) != 0 {
		t.Errorf("a failed download left %v", entries)
	}
}
