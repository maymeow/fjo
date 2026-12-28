package cmdutil

import (
	"io"
	"os"
	"strings"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/fjoerr"
)

// maxSecretBytes caps one secret value read from a file or standard input.
const maxSecretBytes = 64 << 10

// SecretSource describes where one secret value comes from (BACKLOG B-67): a
// file, standard input, or a hidden terminal prompt. The value itself never
// travels through a flag, the environment, or a log line.
type SecretSource struct {
	// File is the path to read the value from; "-" reads standard input.
	// Empty means no file was named.
	File string
	// Prompt asks for the value with a hidden terminal prompt instead of
	// reading a file or standard input.
	Prompt bool
}

// ReadsStdin reports whether ReadSecret would read standard input for this
// source, so a caller can reject two stdin sources in one invocation (B-67)
// before any request is sent. An explicit "-" counts as stdin even on a
// terminal, where ReadSecret refuses instead of reading.
func (s SecretSource) ReadsStdin(f *app.Factory) bool {
	switch {
	case s.Prompt:
		return false
	case s.File == "-":
		return true
	case s.File != "":
		return false
	}
	return !f.IO.IsStdinTTY()
}

// CheckSecretSources rejects an invocation in which more than one source
// would read standard input (B-67): a single stream cannot hold two values.
// Pass every source the command may read, before any request is sent.
func CheckSecretSources(f *app.Factory, sources ...SecretSource) error {
	fromStdin := 0
	for _, s := range sources {
		if s.ReadsStdin(f) {
			fromStdin++
		}
	}
	if fromStdin > 1 {
		return fjoerr.Usage("at most one value may be read from standard input in one invocation").
			WithHint("pass all but one of the values in a file")
	}
	return nil
}

// ReadSecret reads one secret value from src, validates it, and registers it
// with f.Redactor so debug output and error messages cannot leak it. The
// value is capped at 64 KiB, trailing newlines are trimmed, and an empty
// value is rejected. The value comes from the file src.File names, from
// standard input when src.File is "-" or no file was named and stdin is not
// a terminal, or from a hidden prompt when src.Prompt is set or no file was
// named and stdin is a terminal. Prompting without a terminal is refused
// with a usage error (exit 10). The value is never echoed, logged, or
// included in an error message.
//
// noun names the value in messages, for example "webhook secret" or
// "authorization header".
func ReadSecret(f *app.Factory, src SecretSource, noun string) (string, error) {
	value, err := readSecretValue(f, src, noun)
	if err != nil {
		return "", err
	}
	f.Redactor.Add(value)
	return value, nil
}

func readSecretValue(f *app.Factory, src SecretSource, noun string) (string, error) {
	switch {
	case src.File != "" && src.File != "-":
		if src.Prompt {
			return "", fjoerr.Usage("the %s cannot come from both a file and a prompt", noun)
		}
		return readSecretFile(src.File, noun)
	case src.File == "-":
		if src.Prompt {
			return "", fjoerr.Usage("the %s cannot come from both standard input and a prompt", noun)
		}
		if f.IO.IsStdinTTY() {
			return "", fjoerr.Usage("standard input is a terminal, so the %s cannot be read from it", noun).
				WithHint("pipe the value to standard input or pass a file")
		}
		return readSecretStream(f.IO.In, "standard input", noun)
	case src.Prompt:
		return promptSecret(f, noun)
	case !f.IO.IsStdinTTY():
		return readSecretStream(f.IO.In, "standard input", noun)
	}
	return promptSecret(f, noun)
}

func readSecretFile(path, noun string) (value string, err error) {
	file, err := os.Open(path) //nolint:gosec // the user names the file to read the secret from
	if err != nil {
		return "", fjoerr.Wrap(fjoerr.KindGeneral, err, "open the file holding the %s", noun)
	}
	defer func() { err = fjoerr.JoinCleanup(err, file.Close()) }()
	return readSecretStream(file, path, noun)
}

func readSecretStream(r io.Reader, source, noun string) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxSecretBytes+1))
	if err != nil {
		return "", fjoerr.Wrap(fjoerr.KindGeneral, err, "read the %s from %s", noun, source)
	}
	return checkSecretValue(string(data), source, noun)
}

func promptSecret(f *app.Factory, noun string) (string, error) {
	if !f.IO.CanPrompt() {
		return "", fjoerr.Usage("cannot prompt for the %s when not running interactively", noun).
			WithHint("pass the value in a file or pipe it to standard input")
	}
	raw, err := f.Prompter.Password("Enter the " + noun + ":")
	if err != nil {
		return "", err
	}
	return checkSecretValue(raw, "the prompt", noun)
}

// checkSecretValue rejects oversized raw input before trimming, then trims
// trailing newlines and rejects empty values; source names where the raw
// value came from in messages.
func checkSecretValue(raw, source, noun string) (string, error) {
	if len(raw) > maxSecretBytes {
		return "", fjoerr.Usage("the %s from %s is larger than %d KiB", noun, source, maxSecretBytes>>10)
	}
	value := strings.TrimRight(raw, "\r\n")
	if value == "" {
		return "", fjoerr.Usage("the %s from %s is empty", noun, source)
	}
	return value, nil
}
