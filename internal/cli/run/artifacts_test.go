package run_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

const artifactsPath = runsPath + "/7/artifacts"

const artifactsJSON = `[
	{"id":91,"run_id":7,"name":"coverage","size_in_bytes":7,"expired":false,
	 "created_at":"2026-12-06T10:00:00Z","updated_at":"2026-12-06T10:00:00Z","expires_at":"2027-01-06T10:00:00Z",
	 "archive_download_url":"https://forge.example/api/v1/repos/org/project/actions/artifacts/91/zip"},
	{"id":92,"run_id":7,"name":"report","size_in_bytes":42,"expired":true,
	 "created_at":"2026-12-06T10:00:00Z","updated_at":"2026-12-06T10:00:00Z","expires_at":"2026-12-06T11:00:00Z",
	 "archive_download_url":"https://forge.example/api/v1/repos/org/project/actions/artifacts/92/zip"}
]`

const coverageJSON = `[
	{"id":91,"run_id":7,"name":"coverage","size_in_bytes":7,"expired":false,
	 "created_at":"2026-12-06T10:00:00Z","updated_at":"2026-12-06T10:00:00Z","expires_at":"2027-01-06T10:00:00Z",
	 "archive_download_url":"https://forge.example/api/v1/repos/org/project/actions/artifacts/91/zip"}
]`

// artifactsRoutes answers the artifact list and the ZIP downloads.
func artifactsRoutes(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case artifactsPath:
			if r.URL.Query().Get("name") == "coverage" {
				fmt.Fprint(w, coverageJSON)
				return
			}
			if r.URL.Query().Get("name") != "" {
				fmt.Fprint(w, `[]`)
				return
			}
			fmt.Fprint(w, artifactsJSON)
		case apiPath + "/artifacts/91/zip":
			fmt.Fprint(w, "ZIPDATA")
		case apiPath + "/artifacts/93/zip":
			w.Header().Set("Content-Length", "8")
			fmt.Fprint(w, "ZIPDATA") // one byte short of Content-Length
		case apiPath + "/artifacts/92/zip":
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"message":"artifact has expired"}`)
		case runsPath + "/404/artifacts":
			http.NotFound(w, r)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}
}

func TestArtifactsTable(t *testing.T) {
	got := run(t, forgejo17(t, artifactsRoutes(t)), false, "artifacts", "7")
	want := "coverage\t7\tno\t2027-01-06T10:00:00Z\t91\nreport\t42\tyes\t2026-12-06T11:00:00Z\t92\n"
	if got.code != 0 || got.stdout != want {
		t.Fatalf("%+v\nwant stdout %q", got, want)
	}
}

func TestArtifactsNameFilter(t *testing.T) {
	got := run(t, forgejo17(t, artifactsRoutes(t)), false, "artifacts", "7", "-n", "coverage")
	if got.code != 0 || !strings.Contains(got.stdout, "coverage") || strings.Contains(got.stdout, "report") {
		t.Fatalf("%+v", got)
	}
	got = run(t, forgejo17(t, artifactsRoutes(t)), false, "artifacts", "7", "-n", "nothing")
	if got.code != 0 || got.stdout != "" || !strings.Contains(got.stderr, "run 7 has no artifacts") {
		t.Fatalf("%+v", got)
	}
}

func TestArtifactsJSON(t *testing.T) {
	got := run(t, forgejo17(t, artifactsRoutes(t)), false, "artifacts", "7", "--json", "databaseId,name,sizeInBytes,expired,expiresAt,archiveUrl")
	if got.code != 0 {
		t.Fatalf("%+v", got)
	}
	for _, want := range []string{
		`"databaseId":91`, `"name":"coverage"`, `"sizeInBytes":7`, `"expired":false`,
		`"expiresAt":"2027-01-06T10:00:00Z"`, `"archiveUrl":"https://forge.example/api/v1/repos/org/project/actions/artifacts/91/zip"`,
		`"expired":true`,
	} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout lacks %s:\n%s", want, got.stdout)
		}
	}
}

// B-9: a bad run ID on Forgejo 17 is "not found" (12), a missing endpoint on
// 15 is "unsupported" (15).
func TestArtifactsOfAnUnknownRunOnForgejo17IsNotFound(t *testing.T) {
	got := run(t, forgejo17(t, artifactsRoutes(t)), false, "artifacts", "404")
	if got.code != fjoerr.ExitNotFound || !strings.Contains(got.stderr, "run 404 not found in org/project") {
		t.Fatalf("%+v", got)
	}
}

func TestArtifactsOnForgejo15AreUnsupported(t *testing.T) {
	cases := []struct {
		name        string
		wantVersion string
		handler     http.HandlerFunc
	}{
		{"version table", "15.0.11", forgejo(t, "15.0.11+gitea-1.22.0", "", noRequests(t))},
		{"swagger", "16.0.0", forgejo(t, "16.0.0+gitea-1.22.0", "forgejo-v15.0.11.json", noRequests(t))},
	}
	for _, tc := range cases {
		for _, args := range [][]string{{"artifacts", "7"}, {"download", "7"}} {
			got := run(t, tc.handler, false, args...)
			if got.code != fjoerr.ExitUnsupported || !strings.Contains(got.stderr, "needs Forgejo 17") || !strings.Contains(got.stderr, tc.wantVersion) {
				t.Errorf("%s %v: %+v", tc.name, args, got)
			}
		}
	}
}

func TestArtifactsNeedARunIDOutsideATerminal(t *testing.T) {
	for _, args := range [][]string{{"artifacts"}, {"download"}} {
		if got := run(t, forgejo17(t, noRequests(t)), false, args...); got.code != fjoerr.ExitUsage {
			t.Errorf("%v: %+v", args, got)
		}
	}
}

func TestDownloadArtifact(t *testing.T) {
	dir := t.TempDir()
	got := run(t, forgejo17(t, artifactsRoutes(t)), false, "download", "7", "-n", "coverage", "-D", dir)
	if got.code != 0 {
		t.Fatalf("%+v", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, "coverage.zip"))
	if err != nil || string(data) != "ZIPDATA" {
		t.Fatalf("coverage.zip = %q, %v", data, err)
	}
}

// Bare `run download` skips expired artifacts (like gh run download) and
// downloads the remaining ones.
func TestDownloadAllArtifactsOfARunSkipsExpired(t *testing.T) {
	dir := t.TempDir()
	got := run(t, forgejo17(t, artifactsRoutes(t)), false, "download", "7", "-D", dir)
	if got.code != 0 {
		t.Fatalf("%+v", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, "coverage.zip"))
	if err != nil || string(data) != "ZIPDATA" {
		t.Fatalf("coverage.zip = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "report.zip")); !os.IsNotExist(err) {
		t.Errorf("expired artifact was downloaded anyway: %v", err)
	}
}

func TestDownloadFailsBeforeWritingWhenAnySelectedArtifactIsExpired(t *testing.T) {
	dir := t.TempDir()
	got := run(t, forgejo17(t, artifactsRoutes(t)), false, "download", "7", "-n", "coverage", "-n", "report", "-D", dir)
	if got.code != fjoerr.ExitConflict || !strings.Contains(got.stderr, `"report"`) || !strings.Contains(got.stderr, "expired") {
		t.Fatalf("%+v", got)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("failed multi-artifact download wrote files: %v (err %v)", entries, err)
	}
}

func TestDownloadWhenAllArtifactsExpiredIsAConflict(t *testing.T) {
	dir := t.TempDir()
	allExpired := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == artifactsPath {
			fmt.Fprint(w, `[{"id":92,"run_id":7,"name":"report","size_in_bytes":42,"expired":true,"archive_download_url":"x"}]`)
			return
		}
		noRequests(t)(w, r)
	}
	got := run(t, forgejo17(t, allExpired), false, "download", "7", "-D", dir)
	if got.code != fjoerr.ExitConflict || !strings.Contains(got.stderr, "expired") {
		t.Fatalf("%+v", got)
	}
}

func TestDownloadChecksAllExistingTargetsBeforeDownloading(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "second.zip"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	twoValid := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == artifactsPath {
			fmt.Fprint(w, `[
				{"id":91,"run_id":7,"name":"first","size_in_bytes":7,"expired":false,"archive_download_url":"x"},
				{"id":94,"run_id":7,"name":"second","size_in_bytes":7,"expired":false,"archive_download_url":"y"}
			]`)
			return
		}
		noRequests(t)(w, r)
	}
	got := run(t, forgejo17(t, twoValid), false, "download", "7", "-D", dir)
	if got.code != fjoerr.ExitConflict || !strings.Contains(got.stderr, "second.zip already exists") {
		t.Fatalf("%+v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "first.zip")); !os.IsNotExist(err) {
		t.Errorf("first.zip was written despite second.zip conflict: %v", err)
	}
}

func TestDownloadArtifactWithUnknownNameIsNotFound(t *testing.T) {
	dir := t.TempDir()
	got := run(t, forgejo17(t, artifactsRoutes(t)), false, "download", "7", "-n", "nothing", "-D", dir)
	if got.code != fjoerr.ExitNotFound || !strings.Contains(got.stderr, `no artifact named "nothing"`) {
		t.Fatalf("%+v", got)
	}
}

func TestDownloadOfAnUnknownRunIsNotFound(t *testing.T) {
	got := run(t, forgejo17(t, artifactsRoutes(t)), false, "download", "404", "-D", t.TempDir())
	if got.code != fjoerr.ExitNotFound || !strings.Contains(got.stderr, "run 404 not found in org/project") {
		t.Fatalf("%+v", got)
	}
}

// A short transfer must fail and leave no partial file behind.
func TestDownloadShortTransferLeavesNoFile(t *testing.T) {
	dir := t.TempDir()
	listOnly := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == artifactsPath {
			fmt.Fprint(w, `[{"id":93,"run_id":7,"name":"short","size_in_bytes":8,"expired":false,"archive_download_url":"x"}]`)
			return
		}
		artifactsRoutes(t)(w, r)
	}
	got := run(t, forgejo17(t, listOnly), false, "download", "7", "-D", dir)
	if got.code != fjoerr.ExitUnavailable || !strings.Contains(got.stderr, "unexpected EOF") {
		t.Fatalf("short transfer: %+v", got)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("a failed download left files behind: %v (err %v)", entries, err)
	}
}

func TestDownloadRepeatedNameIsDownloadedOnce(t *testing.T) {
	dir := t.TempDir()
	got := run(t, forgejo17(t, artifactsRoutes(t)), false, "download", "7", "-n", "coverage", "-n", "coverage", "-D", dir)
	if got.code != 0 {
		t.Fatalf("%+v", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, "coverage.zip"))
	if err != nil || string(data) != "ZIPDATA" {
		t.Fatalf("coverage.zip = %q, %v", data, err)
	}
}

func TestDownloadSkipExistingKeepsTheFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "coverage.zip"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := run(t, forgejo17(t, artifactsRoutes(t)), false, "download", "7", "-n", "coverage", "-D", dir, "--skip-existing")
	if got.code != 0 {
		t.Fatalf("%+v", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, "coverage.zip"))
	if err != nil || string(data) != "old" {
		t.Fatalf("existing file was overwritten: %q, %v", data, err)
	}
}

// §7.4: the ZIP endpoint may redirect to the artifact storage on another
// host; the token must not follow it.
func TestDownloadDoesNotLeakTheTokenAcrossRedirects(t *testing.T) {
	var otherAuth atomic.Value
	otherAuth.Store("unset")
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		otherAuth.Store(r.Header.Get("Authorization"))
		fmt.Fprint(w, "ZIPDATA")
	}))
	t.Cleanup(other.Close)

	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == apiPath+"/artifacts/91/zip" {
			http.Redirect(w, r, other.URL+"/storage/91.zip", http.StatusFound)
			return
		}
		artifactsRoutes(t)(w, r)
	}
	dir := t.TempDir()
	got := run(t, forgejo17(t, handler), false, "download", "7", "-n", "coverage", "-D", dir)
	if got.code != 0 {
		t.Fatalf("%+v", got)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "coverage.zip")); err != nil || string(data) != "ZIPDATA" {
		t.Errorf("coverage.zip = %q, %v", data, err)
	}
	if got := otherAuth.Load(); got != "" {
		t.Errorf("token leaked to the artifact storage on redirect: %q", got)
	}
}
