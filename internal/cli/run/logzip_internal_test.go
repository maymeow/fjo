package run

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
)

type zipEntry struct {
	name    string
	content string
	mode    fs.FileMode
}

func buildZip(t *testing.T, entries ...zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range entries {
		header := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			header.SetMode(e.mode)
		}
		part, err := w.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, e.content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

var testLimits = archiveLimits{archiveBytes: 1 << 20, unpackedBytes: 1 << 16, entries: 5}

func TestUnpackLogArchiveWritesOneFilePerJob(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	data := buildZip(t,
		zipEntry{name: "build-12-attempt-1.log", content: "compiling\n"},
		zipEntry{name: "test (linux)-13-attempt-2.log", content: "ok\n"},
	)
	written, err := unpackLogArchive(bytes.NewReader(data), dir, cmdutil.ExistingFail, testLimits)
	if err != nil || written != 2 {
		t.Fatalf("written = %d, err = %v", written, err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "test (linux)-13-attempt-2.log"))
	if err != nil || string(got) != "ok\n" {
		t.Fatalf("content %q, err %v", got, err)
	}
	if len(names(t, dir)) != 2 {
		t.Errorf("directory holds %v (a temporary archive was left behind)", names(t, dir))
	}
}

func TestUnpackLogArchiveRejectsUnsafeArchivesBeforeWritingAnything(t *testing.T) {
	good := zipEntry{name: "good.log", content: "fine"}
	cases := map[string][]zipEntry{
		"parent directory":       {good, {name: "../evil.log", content: "x"}},
		"deep traversal":         {good, {name: "a/../../evil.log", content: "x"}},
		"absolute path":          {good, {name: "/etc/cron.d/evil", content: "x"}},
		"subdirectory":           {good, {name: "sub/evil.log", content: "x"}},
		"directory entry":        {good, {name: "sub/", content: ""}},
		"backslash":              {good, {name: `..\evil.log`, content: "x"}},
		"dot name":               {good, {name: "..", content: "x"}},
		"control character":      {good, {name: "bad\x1b[2Jname.log", content: "x"}},
		"symlink":                {good, {name: "link.log", content: "/etc/passwd", mode: fs.ModeSymlink | 0o777}},
		"repeated name":          {good, {name: "good.log", content: "again"}},
		"name differing in case": {good, {name: "Good.log", content: "again"}},
		"too many files":         {good, {name: "2.log"}, {name: "3.log"}, {name: "4.log"}, {name: "5.log"}, {name: "6.log"}},
		"declared size over":     {good, {name: "big.log", content: strings.Repeat("a", 1<<17)}},
	}
	for name, entries := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			_, err := unpackLogArchive(bytes.NewReader(buildZip(t, entries...)), dir, cmdutil.ExistingFail, testLimits)
			if err == nil {
				t.Fatal("an unsafe archive was accepted")
			}
			if left := names(t, dir); len(left) != 0 {
				t.Errorf("directory holds %v after a rejected archive", left)
			}
			if _, statErr := os.Stat(filepath.Join(filepath.Dir(dir), "evil.log")); statErr == nil {
				t.Error("a file escaped the target directory")
			}
		})
	}
}

func TestUnpackLogArchiveRejectsWindowsReservedNames(t *testing.T) {
	data := buildZip(t, zipEntry{name: "NUL.log", content: "x"})
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if err := checkEntries(zr.File, true, testLimits); err == nil {
		t.Error("a reserved Windows name was accepted")
	}
	if err := checkEntries(zr.File, false, testLimits); err != nil {
		t.Errorf("NUL.log is fine on POSIX: %v", err)
	}
}

func TestUnpackEntryStopsAtTheBudget(t *testing.T) {
	for name, declared := range map[string]uint64{"honest header": 0, "header that lies about the size": 1} {
		t.Run(name, func(t *testing.T) {
			data := buildZip(t, zipEntry{name: "big.log", content: strings.Repeat("a", 10_000)})
			zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			entry := zr.File[0]
			if declared != 0 {
				entry.UncompressedSize64 = declared
			}
			dir := t.TempDir()
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := root.Close(); err != nil {
					t.Error(err)
				}
			}()
			if _, _, err = unpackEntry(root, entry, cmdutil.ExistingFail, 100, testLimits); err == nil {
				t.Fatal("an entry above the budget was unpacked")
			}
			if left := names(t, dir); len(left) != 0 {
				t.Errorf("the entry left %v behind", left)
			}
		})
	}
}

func TestUnpackLogArchiveRejectsAnArchiveThatIsTooLarge(t *testing.T) {
	dir := t.TempDir()
	limits := testLimits
	limits.archiveBytes = 10
	_, err := unpackLogArchive(bytes.NewReader(buildZip(t, zipEntry{name: "a.log", content: "data"})), dir, cmdutil.ExistingFail, limits)
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("err = %v", err)
	}
	if left := names(t, dir); len(left) != 0 {
		t.Errorf("directory holds %v", left)
	}
}

func TestUnpackLogArchiveRejectsGarbage(t *testing.T) {
	dir := t.TempDir()
	_, err := unpackLogArchive(strings.NewReader("<html>not a zip</html>"), dir, cmdutil.ExistingFail, testLimits)
	if err == nil || !strings.Contains(err.Error(), "invalid log archive") {
		t.Fatalf("err = %v", err)
	}
	if left := names(t, dir); len(left) != 0 {
		t.Errorf("directory holds %v", left)
	}
}

type brokenBody struct {
	data []byte
	err  error
}

func (b *brokenBody) Read(p []byte) (int, error) {
	if len(b.data) == 0 {
		return 0, b.err
	}
	n := copy(p, b.data)
	b.data = b.data[n:]
	return n, nil
}

func TestInterruptedDownloadLeavesNoPartialFile(t *testing.T) {
	boom := errors.New("connection reset")
	data := buildZip(t, zipEntry{name: "a.log", content: strings.Repeat("log line\n", 100)})
	half := data[:len(data)/2]

	saveDir := t.TempDir()
	saved, err := saveLogArchive(&brokenBody{data: half, err: boom}, saveDir, "run-1-logs.zip", cmdutil.ExistingFail, testLimits)
	if saved || !errors.Is(err, boom) || fjoerr.KindOf(err) != fjoerr.KindUnavailable {
		t.Fatalf("saved = %v, err = %v", saved, err)
	}
	if left := names(t, saveDir); len(left) != 0 {
		t.Errorf("saving left %v", left)
	}

	unpackDir := t.TempDir()
	if _, err := unpackLogArchive(&brokenBody{data: half, err: boom}, unpackDir, cmdutil.ExistingFail, testLimits); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if left := names(t, unpackDir); len(left) != 0 {
		t.Errorf("unpacking left %v", left)
	}
}

func TestUnpackLogArchiveHonoursTheExistingFilePolicy(t *testing.T) {
	data := buildZip(t, zipEntry{name: "a.log", content: "new"}, zipEntry{name: "b.log", content: "new"})
	setup := func() string {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.log"), []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	dir := setup()
	if _, err := unpackLogArchive(bytes.NewReader(data), dir, cmdutil.ExistingFail, testLimits); fjoerr.KindOf(err) != fjoerr.KindConflict {
		t.Errorf("err = %v, want a conflict", err)
	}
	dir = setup()
	written, err := unpackLogArchive(bytes.NewReader(data), dir, cmdutil.ExistingSkip, testLimits)
	if err != nil || written != 1 {
		t.Errorf("skip: written = %d, err = %v", written, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.log")); string(got) != "old" {
		t.Errorf("skip replaced the file: %q", got)
	}
	dir = setup()
	written, err = unpackLogArchive(bytes.NewReader(data), dir, cmdutil.ExistingOverwrite, testLimits)
	if err != nil || written != 2 {
		t.Errorf("clobber: written = %d, err = %v", written, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.log")); string(got) != "new" {
		t.Errorf("clobber kept the old file: %q", got)
	}
}

func TestUnpackLogArchiveWritesNothingWhenALaterEntryAlreadyExists(t *testing.T) {
	data := buildZip(t,
		zipEntry{name: "a.log", content: "new"},
		zipEntry{name: "b.log", content: "new"},
		zipEntry{name: "c.log", content: "new"},
	)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "c.log"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	written, err := unpackLogArchive(bytes.NewReader(data), dir, cmdutil.ExistingFail, testLimits)
	if fjoerr.KindOf(err) != fjoerr.KindConflict || written != 0 {
		t.Fatalf("written = %d, err = %v, want a conflict before any file", written, err)
	}
	if left := names(t, dir); len(left) != 1 || left[0] != "c.log" {
		t.Errorf("directory holds %v, want only the old c.log", left)
	}
}
