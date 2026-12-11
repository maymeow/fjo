package cmdutil_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Messages that must live only in cmdutil so command packages cannot fork
// their own wording (or forget a check) for shared download flags.
var sharedDownloadMessages = []string{
	"--clobber and --skip-existing cannot be combined",
	"--dir requires a directory",
}

// Phrases that mark a hand-rolled copy of cmdutil.StreamError's switch.
var streamErrorMarkers = []string{
	"WriteError(",
	"ctx.Err()",
	"KindUnavailable",
}

// TestSharedDownloadHelpersAreNotCopied fails when a command package
// reintroduces the Usage strings or the write/cancel/network classification
// that belong in cmdutil (the duplication from run download vs release
// download / run logs).
func TestSharedDownloadHelpersAreNotCopied(t *testing.T) {
	root := filepath.Join("..")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "cmdutil", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(data)
		rel := filepath.ToSlash(path)
		for _, msg := range sharedDownloadMessages {
			if strings.Contains(text, msg) {
				t.Errorf("%s embeds %q; call cmdutil.CheckClobberFlags or cmdutil.RequireDir", rel, msg)
			}
		}
		hasAll := true
		for _, marker := range streamErrorMarkers {
			if !strings.Contains(text, marker) {
				hasAll = false
				break
			}
		}
		if hasAll {
			t.Errorf("%s reimplements stream copy classification; call cmdutil.StreamError", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
