package cmdutil

import (
	"encoding/base64"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/fjoerr"
)

const maxKeyBytes = 64 << 10

var openSSHKeyPrefixes = []string{"ssh-", "ecdsa-sha2-", "sk-"}

// ReadKeyInput returns the trimmed public key from keyFile, or from standard
// input when keyFile is empty or "-". Standard input must not be a terminal.
// Only input shaped like a public key is returned, so that a private key or
// another file named by mistake is never sent to the server.
func ReadKeyInput(f *app.Factory, keyFile string) (string, error) {
	if keyFile != "" && keyFile != "-" {
		return readKeyFile(keyFile)
	}
	if f.IO.IsStdinTTY() {
		return "", fjoerr.Usage("no public key: pass --key-file or pipe the key to standard input")
	}
	return readKey(f.IO.In, "standard input")
}

func readKeyFile(path string) (key string, err error) {
	file, err := os.Open(path) //nolint:gosec // the user names the key file to upload
	if err != nil {
		return "", fjoerr.Wrap(fjoerr.KindGeneral, err, "open key file")
	}
	defer func() { err = fjoerr.JoinCleanup(err, file.Close()) }()
	return readKey(file, "the key file")
}

func readKey(r io.Reader, source string) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxKeyBytes+1))
	if err != nil {
		return "", fjoerr.Wrap(fjoerr.KindGeneral, err, "read public key from %s", source)
	}
	if len(data) > maxKeyBytes {
		return "", fjoerr.Usage("the public key from %s is larger than %d KiB", source, maxKeyBytes>>10)
	}
	key := strings.TrimSpace(string(data))
	if key == "" {
		return "", fjoerr.Usage("the public key from %s is empty", source)
	}
	if isPrivateKey(key) {
		return "", fjoerr.Usage("%s holds a private key, which was not sent", source).
			WithHint("pass the public key instead, usually the file ending in .pub")
	}
	if !isPublicKey(key) {
		return "", fjoerr.Usage("%s does not hold a public key, so it was not sent", source).
			WithHint("pass one OpenSSH, SSH2 or PEM public key, usually the file ending in .pub")
	}
	return key, nil
}

func isPrivateKey(key string) bool {
	return strings.Contains(key, "PRIVATE KEY-") || strings.Contains(key, "PRIVATE KEY ----") ||
		strings.HasPrefix(key, "PuTTY-User-Key-File-")
}

// isPublicKey accepts the public key forms Forgejo takes.
func isPublicKey(key string) bool {
	if body, ok := blockBody(key, "---- BEGIN SSH2 PUBLIC KEY ----", "---- END SSH2 PUBLIC KEY ----"); ok {
		return isBase64Block(skipSSH2Headers(body))
	}
	for _, label := range []string{"PUBLIC KEY", "RSA PUBLIC KEY"} {
		if body, ok := blockBody(key, "-----BEGIN "+label+"-----", "-----END "+label+"-----"); ok {
			return isBase64Block(body)
		}
	}
	return isOpenSSHPublicKey(key)
}

func isOpenSSHPublicKey(key string) bool {
	fields := strings.Fields(key)
	if strings.ContainsAny(key, "\r\n") || len(fields) < 2 {
		return false
	}
	if !slices.ContainsFunc(openSSHKeyPrefixes, func(p string) bool { return strings.HasPrefix(fields[0], p) }) {
		return false
	}
	_, err := base64.StdEncoding.DecodeString(fields[1])
	return err == nil
}

// blockBody returns the text between begin and end when the two markers
// enclose the whole key.
func blockBody(key, begin, end string) (string, bool) {
	after, found := strings.CutPrefix(key, begin)
	if !found {
		return "", false
	}
	body, rest, found := strings.Cut(after, end)
	return body, found && rest == ""
}

// skipSSH2Headers drops the RFC 4716 header lines, and their backslash
// continuations, that precede the key data.
func skipSSH2Headers(body string) string {
	lines := strings.Split(strings.TrimSpace(body), "\n")
	continued := false
	for len(lines) > 0 && (continued || strings.Contains(lines[0], ":")) {
		continued = strings.HasSuffix(strings.TrimSpace(lines[0]), `\`)
		lines = lines[1:]
	}
	return strings.Join(lines, "\n")
}

func isBase64Block(body string) bool {
	data := strings.Join(strings.Fields(body), "")
	_, err := base64.StdEncoding.DecodeString(data)
	return data != "" && err == nil
}
