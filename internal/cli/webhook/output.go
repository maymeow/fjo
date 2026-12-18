package webhook

import (
	"time"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
)

// HookView is the single masked output projection of an api.Hook. Every
// `fjo webhook` output form — table, detail and --json/--jq/--template —
// renders this type, built only by newHookView, so a credential cannot reach
// the terminal through a projection that forgot to mask it (BACKLOG B-68):
//
//   - AuthorizationHeader appears only as the HasAuthorizationHeader
//     set/unset indicator, never as the raw value.
//   - Config never contains the "secret" entry.
//   - Every server-provided string is collapsed to one sanitized line so
//     control sequences cannot inject into terminal output.
type HookView struct {
	ID                     int64             `json:"id"`
	Type                   string            `json:"type"`
	URL                    string            `json:"url"`
	ContentType            string            `json:"contentType"`
	Active                 bool              `json:"active"`
	Events                 []string          `json:"events"`
	BranchFilter           string            `json:"branchFilter"`
	Config                 map[string]string `json:"config"`
	HasAuthorizationHeader bool              `json:"hasAuthorizationHeader"`
	CreatedAt              *time.Time        `json:"createdAt"`
	UpdatedAt              *time.Time        `json:"updatedAt"`
}

// HookFields lists the selectable fields for `webhook ... --json`; it is the
// single source of truth for the JSON field names and the
// <!-- json-fields:HookFields --> catalogue in docs/commands.md.
var HookFields = []string{
	"active", "branchFilter", "config", "contentType", "createdAt", "events",
	"hasAuthorizationHeader", "id", "type", "updatedAt", "url",
}

// newHookView projects h into the masked HookView. A non-empty
// AuthorizationHeader, and a config secret the server echoed back, are
// registered with the redactor first so --debug diagnostics and error
// messages cannot leak them. f must come from app.New (non-nil Redactor).
func newHookView(f *app.Factory, h api.Hook) HookView {
	if h.AuthorizationHeader != "" {
		f.Redactor.Add(h.AuthorizationHeader)
	}
	if secret := h.Config["secret"]; secret != "" {
		f.Redactor.Add(secret)
	}
	return HookView{
		ID:                     h.ID,
		Type:                   cmdutil.OneLine(h.Type),
		URL:                    cmdutil.OneLine(h.URL),
		ContentType:            cmdutil.OneLine(h.ContentType),
		Active:                 h.Active,
		Events:                 oneLineStrings(h.Events),
		BranchFilter:           cmdutil.OneLine(h.BranchFilter),
		Config:                 maskedHookConfig(h.Config),
		HasAuthorizationHeader: h.AuthorizationHeader != "",
		CreatedAt:              h.CreatedAt,
		UpdatedAt:              h.UpdatedAt,
	}
}

// oneLineStrings sanitizes every server-provided string in values.
func oneLineStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = cmdutil.OneLine(v)
	}
	return out
}

// maskedHookConfig copies config without the "secret" entry, sanitizing the
// remaining keys and values for terminal output.
func maskedHookConfig(config map[string]string) map[string]string {
	out := make(map[string]string, len(config))
	for k, v := range config {
		if k == "secret" {
			continue
		}
		out[cmdutil.OneLine(k)] = cmdutil.OneLine(v)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
