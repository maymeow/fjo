package cmdutil

import (
	"io"
	"os"
	"strings"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/fjoerr"
)

const maxKeyBytes = 64 << 10

// ReadKeyInput returns the trimmed public key from keyFile, or from standard
// input when keyFile is empty or "-". Standard input must not be a terminal.
// A private key is refused so that it is never sent to the server.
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
	return key, nil
}

func isPrivateKey(key string) bool {
	return strings.Contains(key, "PRIVATE KEY-") || strings.Contains(key, "PRIVATE KEY ----") ||
		strings.HasPrefix(key, "PuTTY-User-Key-File-")
}
