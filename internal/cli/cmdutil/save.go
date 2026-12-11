package cmdutil

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

// ExistingFile says what SaveFile does when the target already exists.
type ExistingFile uint8

// ExistingFile values.
const (
	// ExistingFail refuses to touch the file (exit 13).
	ExistingFail ExistingFile = iota
	// ExistingOverwrite replaces the file.
	ExistingOverwrite
	// ExistingSkip keeps the file and reports that nothing was saved.
	ExistingSkip
)

// ExistingFromFlags maps --clobber and --skip-existing to an ExistingFile.
func ExistingFromFlags(clobber, skipExisting bool) ExistingFile {
	switch {
	case clobber:
		return ExistingOverwrite
	case skipExisting:
		return ExistingSkip
	}
	return ExistingFail
}

// CheckClobberFlags rejects combining --clobber with --skip-existing.
func CheckClobberFlags(clobber, skipExisting bool) error {
	if clobber && skipExisting {
		return fjoerr.Usage("--clobber and --skip-existing cannot be combined")
	}
	return nil
}

// RequireDir rejects an empty --dir value.
func RequireDir(dir string) error {
	if dir == "" {
		return fjoerr.Usage("--dir requires a directory")
	}
	return nil
}

// SaveFile writes name into dir through a temporary file: fill streams the
// content, the file is synced, and only then renamed, so a failed or
// interrupted transfer never leaves a partial file under the final name. It
// creates dir when needed. saved is false when ExistingSkip kept a file.
func SaveFile(dir, name string, existing ExistingFile, fill func(w io.Writer) error) (saved bool, err error) {
	root, err := OpenSaveRoot(dir)
	if err != nil {
		return false, err
	}
	defer func() { err = fjoerr.JoinCleanup(err, root.Close()) }()
	return SaveFileIn(root, name, existing, fill)
}

// OpenSaveRoot creates dir if needed and opens it as a root that confines
// every later path to it, even through symlinks.
func OpenSaveRoot(dir string) (*os.Root, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fjoerr.Wrap(fjoerr.KindGeneral, err, "create directory %s", dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fjoerr.Wrap(fjoerr.KindGeneral, err, "open directory %s", dir)
	}
	return root, nil
}

// SaveFileIn is SaveFile for a directory that is already open. name must be
// a plain file name (see SafeFileName).
func SaveFileIn(root *os.Root, name string, existing ExistingFile, fill func(w io.Writer) error) (saved bool, err error) {
	skip, err := checkTarget(root, name, existing)
	if err != nil || skip {
		return false, err
	}
	temporary, err := TemporaryName()
	if err != nil {
		return false, err
	}
	file, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return false, fjoerr.Wrap(fjoerr.KindGeneral, err, "create a temporary file for %s", output.Sanitize(name))
	}
	err = fill(file)
	if err == nil {
		err = WriteError(file.Sync(), name)
	}
	err = errors.Join(err, WriteError(file.Close(), name))
	if err == nil {
		skip, err = publish(root, temporary, name, existing)
	}
	if err != nil || skip {
		return false, fjoerr.JoinCleanup(err, removeTemporary(root, temporary))
	}
	return true, removeTemporary(root, temporary)
}

// CheckTargets applies the ExistingFile policy to every name before anything
// is written, so a save of several files fails as a whole instead of halfway.
func CheckTargets(root *os.Root, names []string, existing ExistingFile) error {
	for _, name := range names {
		if _, err := checkTarget(root, name, existing); err != nil {
			return err
		}
	}
	return nil
}

// checkTarget applies the ExistingFile policy; it reports true when the file
// exists and must be left alone.
func checkTarget(root *os.Root, name string, existing ExistingFile) (bool, error) {
	_, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fjoerr.Wrap(fjoerr.KindGeneral, err, "check %s", output.Sanitize(name))
	}
	return targetExists(name, existing)
}

func targetExists(name string, existing ExistingFile) (bool, error) {
	switch existing {
	case ExistingSkip:
		return true, nil
	case ExistingOverwrite:
		return false, nil
	}
	return false, fjoerr.New(fjoerr.KindConflict, "%s already exists", output.Sanitize(name)).
		WithHint("use --clobber to overwrite it or --skip-existing to keep it")
}

// publish gives the finished temporary file its final name. Without
// ExistingOverwrite it uses a hard link, which fails when the name is taken,
// so a file that appeared during the transfer is never replaced. The
// temporary name is left for removeTemporary. A file system without hard links
// falls back to a check followed by a rename.
func publish(root *os.Root, temporary, name string, existing ExistingFile) (skip bool, err error) {
	if existing == ExistingOverwrite {
		return false, renameInto(root, temporary, name)
	}
	err = root.Link(temporary, name)
	switch {
	case err == nil:
		return false, nil
	case errors.Is(err, fs.ErrExist):
		return targetExists(name, existing)
	}
	skip, err = checkTarget(root, name, existing)
	if err != nil || skip {
		return skip, err
	}
	return false, renameInto(root, temporary, name)
}

func removeTemporary(root *os.Root, temporary string) error {
	if err := root.Remove(temporary); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fjoerr.Wrap(fjoerr.KindGeneral, err, "remove the temporary file %s", temporary)
	}
	return nil
}

func renameInto(root *os.Root, temporary, name string) error {
	if err := root.Rename(temporary, name); err != nil {
		return fjoerr.Wrap(fjoerr.KindGeneral, err, "save %s", output.Sanitize(name))
	}
	return nil
}

// TemporaryPrefix starts the name of every file SaveFile has not finished.
const TemporaryPrefix = ".fjo-download-"

// TemporaryName returns a fresh name for an unfinished file in a save
// directory.
func TemporaryName() (string, error) {
	random := make([]byte, 6)
	if _, err := rand.Read(random); err != nil {
		return "", fjoerr.Wrap(fjoerr.KindGeneral, err, "generate a temporary file name")
	}
	return TemporaryPrefix + hex.EncodeToString(random) + ".part", nil
}

// ErrWriter remembers the first write error so it can be told apart from a
// read error of the source during io.Copy.
type ErrWriter struct {
	w   io.Writer
	err error
}

// NewErrWriter wraps w.
func NewErrWriter(w io.Writer) *ErrWriter { return &ErrWriter{w: w} }

// Write implements io.Writer.
func (e *ErrWriter) Write(b []byte) (int, error) {
	n, err := e.w.Write(b)
	if err != nil {
		e.err = err
	}
	return n, err
}

// Err returns the first error from the wrapped writer.
func (e *ErrWriter) Err() error { return e.err }

// WriteError wraps a failure to write name; nil stays nil.
func WriteError(err error, name string) error {
	if err == nil {
		return nil
	}
	return fjoerr.Wrap(fjoerr.KindGeneral, err, "write %s", output.Sanitize(name))
}

// StreamError classifies a failed io.Copy into an ErrWriter: a local write
// failure, a cancelled context, or a source/read failure (unavailable).
// readVerb is the verb in the unavailable message (for example "download" or
// "read"); name is sanitized in both messages.
func StreamError(ctx context.Context, writeErr, copyErr error, readVerb, name string) error {
	switch {
	case writeErr != nil:
		return WriteError(writeErr, name)
	case ctx.Err() != nil:
		return ctx.Err()
	case copyErr != nil:
		return fjoerr.Wrap(fjoerr.KindUnavailable, copyErr, "%s %s", readVerb, output.Sanitize(name))
	}
	return nil
}

// SafeFileName rejects a server-supplied name that is not a plain file name.
// With windows set it also rejects reserved device names and characters.
func SafeFileName(name string, windows bool) error {
	bad := name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) ||
		strings.ContainsFunc(name, unicode.IsControl) || filepath.IsAbs(name)
	if windows && !bad {
		stem, _, _ := strings.Cut(name, ".")
		bad = strings.ContainsAny(name, `<>:"|?*`) || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") ||
			isReservedWindowsName(strings.TrimRight(stem, " "))
	}
	if bad {
		return fjoerr.New(fjoerr.KindGeneral, "refusing to save a file with unsafe name %q", name)
	}
	return nil
}

func isReservedWindowsName(stem string) bool {
	upper := strings.ToUpper(stem)
	switch upper {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	if len(upper) == 4 && (strings.HasPrefix(upper, "COM") || strings.HasPrefix(upper, "LPT")) {
		return upper[3] >= '0' && upper[3] <= '9'
	}
	return false
}
