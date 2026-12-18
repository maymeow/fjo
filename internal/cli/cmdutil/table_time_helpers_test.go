package cmdutil_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTableTimeHelperIsNotCopied fails when a command package calls
// output.TimeAgo directly for table cells instead of cmdutil.TableTime
// (the duplication from org/repo/issue/pr list vs ssh-key/deploy-key).
func TestTableTimeHelperIsNotCopied(t *testing.T) {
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
		if strings.Contains(string(data), "output.TimeAgo") {
			t.Errorf("%s calls output.TimeAgo; use cmdutil.TableTime for table timestamps", filepath.ToSlash(path))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
