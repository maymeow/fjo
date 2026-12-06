package run

import (
	"context"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/fjoerr"
)

// requireSupport stops a command that needs a Forgejo 17 endpoint group
// when the server is known not to have it (BACKLOG B-9). It decides from the
// server version or its swagger spec, never from a 404 of the real request,
// because Forgejo 17 also answers 404 for a run or job ID that does not
// exist. An instance that cannot be classified is let through.
func requireSupport(ctx context.Context, client *api.Client, feature string, group func(api.Capabilities) api.Support) error {
	caps, err := client.Capabilities(ctx)
	if err != nil {
		return err
	}
	if group(caps) != api.SupportNo {
		return nil
	}
	return unsupportedError(feature, caps.Version)
}

func unsupportedError(feature, version string) error {
	server := "this server"
	if version != "" {
		server = "this server (Forgejo " + version + ")"
	}
	return fjoerr.New(fjoerr.KindUnsupported, "%s needs Forgejo 17 or later, but %s does not provide it", feature, server).
		WithHint("run list, run view, run watch and workflow run work on Forgejo 15 as well")
}
