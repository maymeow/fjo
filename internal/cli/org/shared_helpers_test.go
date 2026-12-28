package org

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Usage fragments and call sites that must live only in parseOrgName /
// cmdutil.RequireNames, not copied into org command files.
var orgNameMessages = []string{
	"use a plain name, not OWNER/NAME",
	`RequireNames("organization"`,
}

// Flag help that must live only in addOrgPropertyFlags.
var orgPropertyFlagHelp = []string{
	"Display name of the organization",
	"Organization description",
	"Organization website URL",
	"Organization location",
	"Public contact email of the organization",
	`Visibility: "public", "limited" or "private"`,
	"Repository admins may change team access",
}

// TestOrgSharedHelpersAreNotCopied fails when create/edit re-register the
// property flags or when an org command reintroduces a private name check
// instead of parseOrgName (the duplication from Phase 6a).
func TestOrgSharedHelpersAreNotCopied(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		rel := filepath.ToSlash(name)
		if name != "name.go" {
			for _, msg := range orgNameMessages {
				if strings.Contains(text, msg) {
					t.Errorf("%s embeds %q; call parseOrgName", rel, msg)
				}
			}
		}
		if name != "props.go" {
			for _, msg := range orgPropertyFlagHelp {
				if strings.Contains(text, msg) {
					t.Errorf("%s embeds property flag help %q; call addOrgPropertyFlags", rel, msg)
				}
			}
		}
	}
}
