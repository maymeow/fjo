package org

import (
	"strings"
	"testing"
)

func TestParseOrgName(t *testing.T) {
	if _, err := parseOrgName("  "); err == nil || !strings.Contains(err.Error(), "plain name") {
		t.Fatalf("empty = %v", err)
	}
	if _, err := parseOrgName("acme/team"); err == nil || !strings.Contains(err.Error(), "plain name") {
		t.Fatalf("slash = %v", err)
	}
	got, err := parseOrgName("  acme  ")
	if err != nil || got != "acme" {
		t.Fatalf("ok = (%q, %v)", got, err)
	}
}
