package cmdutil_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var hostnameFlagRE = regexp.MustCompile(`String(?:Var)?P?\([^)]*"hostname"`)

// TestHostnameFlagUsesHelper fails when a command package hand-registers
// --hostname instead of calling cmdutil.AddHostnameFlag (the inconsistency
// between org/repo create and ssh-key / auth).
func TestHostnameFlagUsesHelper(t *testing.T) {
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
		if hostnameFlagRE.Match(data) {
			t.Errorf("%s registers --hostname directly; call cmdutil.AddHostnameFlag", filepath.ToSlash(path))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
