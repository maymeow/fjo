package cmdutil_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Phrases that must live only in cmdutil.RequireNames so command packages
// cannot fork their own empty-name Usage wording.
var sharedEmptyNameMessages = []string{
	"%s name must not be empty",
	"name must not be empty",
}

// TestSharedRequireNamesHelperIsNotCopied fails when a command package
// reintroduces the empty-name Usage strings that belong in
// cmdutil.RequireNames (the duplication from org.requireNames vs
// repo.requireUser and similar inline checks).
func TestSharedRequireNamesHelperIsNotCopied(t *testing.T) {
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
		for _, msg := range sharedEmptyNameMessages {
			if strings.Contains(text, msg) {
				t.Errorf("%s embeds %q; call cmdutil.RequireNames", rel, msg)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
