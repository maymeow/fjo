package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const changelogScript = "../../scripts/changelog-assemble.sh"

const sampleChangelog = `# Changelog

## [Unreleased]

## [1.0.0] - 2026-01-01

### Added

- Old entry.

[Unreleased]: https://example.test/r/compare/v1.0.0...HEAD
[1.0.0]: https://example.test/r/releases/tag/v1.0.0
`

const sampleDevLog = `# Dev log

---

## 2026-01-01 — Older entry
Phase: 1

---

## Entry format
`

func runChangelogScript(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil || runtime.GOOS == "windows" {
		t.Skip("needs a POSIX bash (not run on windows)")
	}
	script, err := filepath.Abs(changelogScript)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(context.Background(), "bash", append([]string{script}, args...)...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CHANGELOG_DATE=2026-02-03")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func writeTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func newChangelogTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeTestFile(t, root, "CHANGELOG.md", sampleChangelog)
	writeTestFile(t, root, "docs/CHANGELOG.txt", sampleDevLog)
	return root
}

func TestChangelogFragmentsOfRepoAreValid(t *testing.T) {
	out, err := runChangelogScript(t, "", "--check", "../..")
	if err != nil {
		t.Fatalf("changelog fragments are invalid: %v\n%s", err, out)
	}
}

func TestChangelogCheckRejectsBadFragments(t *testing.T) {
	cases := map[string]struct {
		path    string
		content string
		want    string
	}{
		"unknown type":      {"changelog/x.added-ish.md", "- a\n", "changelog/x.added-ish.md"},
		"uppercase slug":    {"changelog/Foo.added.md", "- a\n", "changelog/Foo.added.md"},
		"missing type":      {"changelog/foo.md", "- a\n", "changelog/foo.md"},
		"empty fragment":    {"changelog/foo.fixed.md", "\n\n", "the first line must be a '- ' bullet"},
		"no bullet":         {"changelog/foo.fixed.md", "Fixed a thing.\n", "the first line must be a '- ' bullet"},
		"leading blank":     {"changelog/foo.fixed.md", "\n- a\n", "the first line must be a '- ' bullet"},
		"dev leading blank": {"changelog/dev/foo.md", "\n## 2026-01-01 — T\nbody\n", "first line must be"},
		"dev no heading":    {"changelog/dev/foo.md", "Phase: 1\n- a\n", "first line must be"},
		"dev only header":   {"changelog/dev/foo.md", "## 2026-01-01 — Title\n", "needs content"},
		"dev bad name":      {"changelog/dev/Foo.md", "## 2026-01-01 — T\nbody\n", "changelog/dev/Foo.md"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root := newChangelogTree(t)
			writeTestFile(t, root, tc.path, tc.content)
			out, err := runChangelogScript(t, "", "--check", root)
			if err == nil {
				t.Fatalf("expected failure, got success:\n%s", out)
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("output %q does not contain %q", out, tc.want)
			}
		})
	}
}

func TestChangelogCheckAcceptsReadmeAndPlaceholder(t *testing.T) {
	root := newChangelogTree(t)
	writeTestFile(t, root, "changelog/README.md", "# Fragments\n")
	writeTestFile(t, root, "changelog/dev/.gitkeep", "")
	writeTestFile(t, root, "changelog/a-one.added.md", "- One.\n")
	if out, err := runChangelogScript(t, "", "--check", root); err != nil {
		t.Fatalf("check failed: %v\n%s", err, out)
	}
}

func TestChangelogReleaseAssemblesFragments(t *testing.T) {
	root := newChangelogTree(t)
	writeTestFile(t, root, "changelog/README.md", "# Fragments\n")
	writeTestFile(t, root, "changelog/dev/.gitkeep", "")
	writeTestFile(t, root, "changelog/b-second.added.md", "- Second.\n")
	writeTestFile(t, root, "changelog/a-first.added.md", "- First.\n  Continued.\n")
	writeTestFile(t, root, "changelog/c-bug.fixed.md", "- Bug.\n")
	writeTestFile(t, root, "changelog/d-gone.removed.md", "- Gone.\n")
	writeTestFile(t, root, "changelog/dev/early.md", "## 2026-01-05 — Early\nPhase: 2\n")
	writeTestFile(t, root, "changelog/dev/late.md", "## 2026-01-09 — Late\nPhase: 2\n")

	out, err := runChangelogScript(t, "", "v1.1.0", root)
	if err != nil {
		t.Fatalf("release failed: %v\n%s", err, out)
	}

	wantChangelog := `# Changelog

## [Unreleased]

## [1.1.0] - 2026-02-03

### Added

- First.
  Continued.
- Second.

### Fixed

- Bug.

### Removed

- Gone.

## [1.0.0] - 2026-01-01

### Added

- Old entry.

[Unreleased]: https://example.test/r/compare/v1.1.0...HEAD
[1.1.0]: https://example.test/r/compare/v1.0.0...v1.1.0
[1.0.0]: https://example.test/r/releases/tag/v1.0.0
`
	if got := readTestFile(t, root, "CHANGELOG.md"); got != wantChangelog {
		t.Fatalf("CHANGELOG.md:\n%s\nwant:\n%s", got, wantChangelog)
	}

	wantDevLog := `# Dev log

---

## 2026-01-09 — Late
Phase: 2

---

## 2026-01-05 — Early
Phase: 2

---

## 2026-01-01 — Older entry
Phase: 1

---

## Entry format
`
	if got := readTestFile(t, root, "docs/CHANGELOG.txt"); got != wantDevLog {
		t.Fatalf("docs/CHANGELOG.txt:\n%s\nwant:\n%s", got, wantDevLog)
	}

	matches, err := filepath.Glob(filepath.Join(root, "changelog", "*.*.md"))
	if err != nil {
		t.Fatal(err)
	}
	devMatches, err := filepath.Glob(filepath.Join(root, "changelog", "dev", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 || len(devMatches) != 0 {
		t.Fatalf("fragments were not deleted: %v %v", matches, devMatches)
	}
	for _, keep := range []string{"changelog/README.md", "changelog/dev/.gitkeep"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(keep))); err != nil {
			t.Fatalf("%s was removed: %v", keep, err)
		}
	}
}

func TestChangelogReleaseRefusals(t *testing.T) {
	cases := map[string]struct {
		setup func(t *testing.T, root string)
		args  []string
		want  string
	}{
		"no fragments": {
			setup: func(*testing.T, string) {},
			args:  []string{"1.1.0"},
			want:  "no fragments",
		},
		"unreleased has entries": {
			setup: func(t *testing.T, root string) {
				writeTestFile(t, root, "changelog/a.added.md", "- A.\n")
				writeTestFile(t, root, "CHANGELOG.md", strings.Replace(sampleChangelog, "## [Unreleased]\n", "## [Unreleased]\n\n### Added\n\n- Legacy.\n", 1))
			},
			args: []string{"1.1.0"},
			want: "has entries",
		},
		"version exists": {
			setup: func(t *testing.T, root string) {
				writeTestFile(t, root, "changelog/a.added.md", "- A.\n")
			},
			args: []string{"1.0.0"},
			want: "already has a section",
		},
		"bad fragment": {
			setup: func(t *testing.T, root string) {
				writeTestFile(t, root, "changelog/a.added.md", "no bullet\n")
			},
			args: []string{"1.1.0"},
			want: "the first line must be a '- ' bullet",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root := newChangelogTree(t)
			tc.setup(t, root)
			before := readTestFile(t, root, "CHANGELOG.md")
			out, err := runChangelogScript(t, "", append(tc.args, root)...)
			if err == nil {
				t.Fatalf("expected failure, got success:\n%s", out)
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("output %q does not contain %q", out, tc.want)
			}
			if got := readTestFile(t, root, "CHANGELOG.md"); got != before {
				t.Fatalf("CHANGELOG.md changed on a refused release:\n%s", got)
			}
		})
	}
}
