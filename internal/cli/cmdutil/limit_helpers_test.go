package cmdutil_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Messages that must live only in cmdutil.CheckLimit so command packages
// cannot fork their own --limit validation wording.
var sharedLimitMessages = []string{
	"invalid --limit %d: must be at least 1",
	"--limit must be at least 1",
}

// TestSharedLimitHelperIsNotCopied fails when a command package reintroduces
// the --limit >= 1 Usage strings that belong in cmdutil.CheckLimit (the
// duplication from org checkLimit vs inline checks in repo/ssh-key/list
// commands).
func TestSharedLimitHelperIsNotCopied(t *testing.T) {
	root := ".."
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
		for _, msg := range sharedLimitMessages {
			if strings.Contains(text, msg) {
				t.Errorf("%s embeds %q; call cmdutil.CheckLimit", rel, msg)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
