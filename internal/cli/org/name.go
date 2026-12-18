package org

import (
	"strings"

	"github.com/maymeow/fjo/internal/fjoerr"
)

// parseOrgName trims an organization argument and rejects empty values or
// OWNER/NAME forms so every org command shares one rule.
func parseOrgName(arg string) (string, error) {
	name := strings.TrimSpace(arg)
	if name == "" || strings.Contains(name, "/") {
		return "", fjoerr.Usage("invalid organization name %q: use a plain name, not OWNER/NAME", arg)
	}
	return name, nil
}
