package cmdutil_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/iostreams"
)

func TestReadKeyInputRefusesPrivateKeys(t *testing.T) {
	inputs := map[string]string{
		"openssh":   "-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----\n",
		"rsa pem":   "-----BEGIN RSA PRIVATE KEY-----\nAAAA\n-----END RSA PRIVATE KEY-----\n",
		"encrypted": "-----BEGIN ENCRYPTED PRIVATE KEY-----\nAAAA\n-----END ENCRYPTED PRIVATE KEY-----\n",
		"ssh2":      "---- BEGIN SSH2 ENCRYPTED PRIVATE KEY ----\nAAAA\n",
		"putty":     "PuTTY-User-Key-File-3: ssh-ed25519\nEncryption: none\n",
	}
	for name, input := range inputs {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "key")
			if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
				t.Fatal(err)
			}
			ios, stdin, _, _ := iostreams.Test()
			stdin.WriteString(input)
			f := &app.Factory{IO: ios}
			for _, keyFile := range []string{path, ""} {
				key, err := cmdutil.ReadKeyInput(f, keyFile)
				if key != "" || fjoerr.ExitCodeOf(err) != fjoerr.ExitUsage {
					t.Errorf("keyFile %q: key returned=%t, err=%v; want usage error", keyFile, key != "", err)
				}
			}
		})
	}
}

func TestReadKeyInputAcceptsPublicKey(t *testing.T) {
	ios, stdin, _, _ := iostreams.Test()
	stdin.WriteString("ssh-ed25519 AAAA private key laptop\n")
	key, err := cmdutil.ReadKeyInput(&app.Factory{IO: ios}, "-")
	if err != nil || key != "ssh-ed25519 AAAA private key laptop" {
		t.Fatalf("key=%q err=%v", key, err)
	}
}
