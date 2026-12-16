package cmdutil_test

import (
	"os"
	"path/filepath"
	"strings"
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

func TestReadKeyInputSourcesAndErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key.pub")
	if err := os.WriteFile(path, []byte(" ssh-ed25519 AAAA test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	large := filepath.Join(t.TempDir(), "large.pub")
	if err := os.WriteFile(large, []byte(strings.Repeat("x", 65537)), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, file, input, want string
		tty, fail               bool
	}{
		{name: "file", file: path, want: "ssh-ed25519 AAAA test"},
		{name: "dash", file: "-", input: " ssh-ed25519 AAAA test\n", want: "ssh-ed25519 AAAA test"},
		{name: "omitted", input: "ssh-ed25519 AAAA test", want: "ssh-ed25519 AAAA test"},
		{name: "terminal", tty: true, fail: true},
		{name: "empty", input: " \n", fail: true},
		{name: "oversized", file: large, fail: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ios, stdin, _, _ := iostreams.Test()
			ios.SetTTY(tc.tty, false, false)
			stdin.WriteString(tc.input)
			got, err := cmdutil.ReadKeyInput(&app.Factory{IO: ios}, tc.file)
			if tc.fail {
				if fjoerr.ExitCodeOf(err) != fjoerr.ExitUsage {
					t.Fatalf("got %q, %v; want usage error", got, err)
				}
			} else if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestParsePositiveID(t *testing.T) {
	for _, raw := range []string{"", "0", "-1", "abc", "9223372036854775808"} {
		if _, err := cmdutil.ParsePositiveID(raw, "key"); fjoerr.ExitCodeOf(err) != fjoerr.ExitUsage {
			t.Errorf("%q: got %v", raw, err)
		}
	}
	if got, err := cmdutil.ParsePositiveID("42", "key"); err != nil || got != 42 {
		t.Errorf("got %d, %v", got, err)
	}
}

func TestReadKeyInputAcceptsOnlyPublicKeys(t *testing.T) {
	const ssh2 = "---- BEGIN SSH2 PUBLIC KEY ----\nComment: \"laptop\"\nAAAA\n---- END SSH2 PUBLIC KEY ----"
	const pkix = "-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----"
	const pkcs1 = "-----BEGIN RSA PUBLIC KEY-----\nAAAA\n-----END RSA PUBLIC KEY-----"
	for name, tc := range map[string]struct {
		input    string
		accepted bool
	}{
		"ed25519":                 {"ssh-ed25519 AAAA", true},
		"rsa with comment":        {"ssh-rsa AAAA me@host", true},
		"ecdsa":                   {"ecdsa-sha2-nistp256 AAAA", true},
		"security key":            {"sk-ssh-ed25519@openssh.com AAAA", true},
		"ssh2 block":              {ssh2, true},
		"pem pkix":                {pkix, true},
		"pem pkcs1":               {pkcs1, true},
		"ssh2 wrapped header":     {"---- BEGIN SSH2 PUBLIC KEY ----\nComment: \"a long comment, \\\nwrapped\"\nAAAA\nAAAA\n---- END SSH2 PUBLIC KEY ----", true},
		"text in pem block":       {"-----BEGIN PUBLIC KEY-----\nhunter2\n-----END PUBLIC KEY-----", false},
		"header in pem block":     {"-----BEGIN PUBLIC KEY-----\nSecret: hunter2\nAAAA\n-----END PUBLIC KEY-----", false},
		"text in ssh2 block":      {"---- BEGIN SSH2 PUBLIC KEY ----\nhunter2\n---- END SSH2 PUBLIC KEY ----", false},
		"empty ssh2 block":        {"---- BEGIN SSH2 PUBLIC KEY ----\nComment: x\n---- END SSH2 PUBLIC KEY ----", false},
		"ssh config":              {"Host *\n  User git", false},
		"token":                   {"0123456789abcdef0123456789abcdef01234567", false},
		"binary":                  {"\x30\x82\x01\x00\x02\x01", false},
		"type without data":       {"ssh-ed25519", false},
		"data not base64":         {"ssh-add -l", false},
		"second line":             {"ssh-ed25519 AAAA\nhunter2", false},
		"text after ssh2 block":   {ssh2 + "\nhunter2", false},
		"text after pem block":    {pkix + "\nhunter2", false},
		"text before pem block":   {"hunter2\n" + pkix, false},
		"certificate":             {"-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----", false},
		"unterminated ssh2 block": {"---- BEGIN SSH2 PUBLIC KEY ----\nAAAA", false},
	} {
		t.Run(name, func(t *testing.T) {
			ios, stdin, _, _ := iostreams.Test()
			stdin.WriteString(tc.input)
			key, err := cmdutil.ReadKeyInput(&app.Factory{IO: ios}, "")
			if tc.accepted && (err != nil || key != tc.input) {
				t.Fatalf("key=%q err=%v; want the input", key, err)
			}
			if !tc.accepted && (key != "" || fjoerr.ExitCodeOf(err) != fjoerr.ExitUsage) {
				t.Fatalf("key returned=%t err=%v; want usage error", key != "", err)
			}
		})
	}
}
