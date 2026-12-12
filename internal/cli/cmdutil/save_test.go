package cmdutil

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

func TestSafeFileName(t *testing.T) {
	for _, tc := range []struct {
		name          string
		posix, window bool
	}{
		{"app.tar.gz", true, true},
		{".hidden", true, true},
		{"", false, false},
		{"..", false, false},
		{"../x", false, false},
		{`a\b`, false, false},
		{"tab\tname", false, false},
		{"CON", true, false},
		{"nul.txt", true, false},
		{"com1.log", true, false},
		{"LPT9", true, false},
		{"console.txt", true, true},
		{"com10", true, true},
		{"c:file", true, false},
		{"trailing.", true, false},
		{"trailing ", true, false},
		{"what?.txt", true, false},
	} {
		if got := SafeFileName(tc.name, false) == nil; got != tc.posix {
			t.Errorf("%q on POSIX: safe = %v", tc.name, got)
		}
		if got := SafeFileName(tc.name, true) == nil; got != tc.window {
			t.Errorf("%q on Windows: safe = %v", tc.name, got)
		}
	}
}

func writeString(s string) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := io.WriteString(w, s)
		return err
	}
}

func leftovers(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestSaveFileCreatesTheDirectoryAndTheFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	saved, err := SaveFile(dir, "log.txt", ExistingFail, writeString("hello"))
	if err != nil || !saved {
		t.Fatalf("saved = %v, err = %v", saved, err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "log.txt"))
	if err != nil || string(got) != "hello" {
		t.Fatalf("content %q, err %v", got, err)
	}
	if names := leftovers(t, dir); len(names) != 1 {
		t.Errorf("directory holds %v", names)
	}
}

func TestSaveFileExistingPolicies(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "log.txt")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		existing  ExistingFile
		wantSaved bool
		wantKind  fjoerr.Kind
		wantData  string
	}{
		{"fail", ExistingFail, false, fjoerr.KindConflict, "old"},
		{"skip", ExistingSkip, false, fjoerr.KindGeneral, "old"},
		{"overwrite", ExistingOverwrite, true, fjoerr.KindGeneral, "new"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
			called := false
			saved, err := SaveFile(dir, "log.txt", tc.existing, func(w io.Writer) error {
				called = true
				return writeString("new")(w)
			})
			if tc.wantKind == fjoerr.KindConflict {
				if fjoerr.KindOf(err) != fjoerr.KindConflict || !strings.Contains(err.Error(), "already exists") {
					t.Fatalf("err = %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if saved != tc.wantSaved {
				t.Errorf("saved = %v", saved)
			}
			if called != (tc.existing == ExistingOverwrite) {
				t.Errorf("fill called = %v", called)
			}
			got, _ := os.ReadFile(target)
			if string(got) != tc.wantData {
				t.Errorf("content %q, want %q", got, tc.wantData)
			}
			if names := leftovers(t, dir); len(names) != 1 {
				t.Errorf("directory holds %v", names)
			}
		})
	}
}

func TestSaveFileFailureLeavesNoPartialFile(t *testing.T) {
	dir := t.TempDir()
	boom := errors.New("connection reset")
	saved, err := SaveFile(dir, "log.txt", ExistingFail, func(w io.Writer) error {
		if err := writeString("half")(w); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) || saved {
		t.Fatalf("saved = %v, err = %v", saved, err)
	}
	if names := leftovers(t, dir); len(names) != 0 {
		t.Errorf("a failed save left %v", names)
	}
}

func TestSaveFileKeepsTheOldFileWhenTheTransferFails(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "log.txt")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := SaveFile(dir, "log.txt", ExistingOverwrite, func(w io.Writer) error {
		_ = writeString("new but incomp")(w)
		return io.ErrUnexpectedEOF
	})
	if err == nil {
		t.Fatal("want an error")
	}
	if got, _ := os.ReadFile(target); string(got) != "old" {
		t.Errorf("content %q, the old file must survive", got)
	}
	if names := leftovers(t, dir); len(names) != 1 {
		t.Errorf("directory holds %v", names)
	}
}

func TestSaveFileDoesNotOverwriteAFileThatAppearedDuringTheTransfer(t *testing.T) {
	for _, existing := range []ExistingFile{ExistingFail, ExistingSkip} {
		dir := t.TempDir()
		target := filepath.Join(dir, "log.txt")
		saved, err := SaveFile(dir, "log.txt", existing, func(w io.Writer) error {
			if err := os.WriteFile(target, []byte("appeared"), 0o600); err != nil {
				return err
			}
			return writeString("new")(w)
		})
		if saved {
			t.Errorf("policy %d saved over a file that appeared", existing)
		}
		if (existing == ExistingFail) != (err != nil) {
			t.Errorf("policy %d: err = %v", existing, err)
		}
		if got, _ := os.ReadFile(target); string(got) != "appeared" {
			t.Errorf("policy %d: content %q", existing, got)
		}
		if names := leftovers(t, dir); len(names) != 1 {
			t.Errorf("policy %d: directory holds %v", existing, names)
		}
	}
}

func TestSaveFileLeavesNoTemporaryFileAfterLinking(t *testing.T) {
	dir := t.TempDir()
	if saved, err := SaveFile(dir, "log.txt", ExistingFail, writeString("data")); !saved || err != nil {
		t.Fatalf("saved = %v, err = %v", saved, err)
	}
	if names := leftovers(t, dir); len(names) != 1 || names[0] != "log.txt" {
		t.Errorf("directory holds %v", names)
	}
}

func TestSaveFileStaysInsideTheDirectory(t *testing.T) {
	outside := t.TempDir()
	dir := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Skip("symlinks are not available:", err)
	}
	_, err := SaveFile(dir, filepath.Join("link", "x.txt"), ExistingFail, writeString("data"))
	if err == nil {
		t.Fatal("a name through a symlink escaped the directory")
	}
	if names := leftovers(t, outside); len(names) != 0 {
		t.Errorf("outside directory holds %v", names)
	}
}

func TestErrWriterRemembersTheWriteError(t *testing.T) {
	w := NewErrWriter(failingWriter{})
	if _, err := io.Copy(w, strings.NewReader("x")); err == nil {
		t.Fatal("want an error")
	}
	if w.Err() == nil {
		t.Error("the write error was not remembered")
	}
	if WriteError(nil, "x") != nil {
		t.Error("nil must stay nil")
	}
}

func TestCheckClobberFlags(t *testing.T) {
	if err := CheckClobberFlags(true, true); err == nil || !strings.Contains(err.Error(), "--clobber and --skip-existing cannot be combined") {
		t.Fatalf("got %v", err)
	}
	if err := CheckClobberFlags(true, false); err != nil {
		t.Fatal(err)
	}
}

func TestRequireDir(t *testing.T) {
	if err := RequireDir(""); err == nil || !strings.Contains(err.Error(), "--dir requires a directory") {
		t.Fatalf("got %v", err)
	}
	if err := RequireDir("."); err != nil {
		t.Fatal(err)
	}
}

func TestStreamErrorClassifiesWriteCancelAndNetwork(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := StreamError(context.Background(), errors.New("disk full"), errors.New("ignored"), "download", "a.zip"); fjoerr.KindOf(got) != fjoerr.KindGeneral || !strings.Contains(got.Error(), "write a.zip") {
		t.Fatalf("write: %v", got)
	}
	if got := StreamError(ctx, nil, errors.New("ignored"), "download", "a.zip"); !errors.Is(got, context.Canceled) {
		t.Fatalf("cancel: %v", got)
	}
	if got := StreamError(context.Background(), nil, errors.New("connection reset"), "download", "a.zip"); fjoerr.KindOf(got) != fjoerr.KindUnavailable || !strings.Contains(got.Error(), "download a.zip") {
		t.Fatalf("network: %v", got)
	}
	if got := StreamError(context.Background(), nil, nil, "download", "a.zip"); got != nil {
		t.Fatalf("nil: %v", got)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }
