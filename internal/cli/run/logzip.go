package run

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"runtime"
	"strings"

	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

// Limits for a log archive from the server. Logs are text, so these are far
// above any real run; they exist so a hostile or broken server cannot fill
// the disk (a ZIP bomb) or the directory.
type archiveLimits struct {
	archiveBytes, unpackedBytes int64
	entries                     int
}

var defaultArchiveLimits = archiveLimits{archiveBytes: 1 << 30, unpackedBytes: 1 << 30, entries: 1000}

// saveLogArchive stores the ZIP stream in dir/name without ever holding it in
// memory. The file appears under its final name only when it is complete.
func saveLogArchive(body io.Reader, dir, name string, existing cmdutil.ExistingFile, limits archiveLimits) (bool, error) {
	return cmdutil.SaveFile(dir, name, existing, func(w io.Writer) error {
		return copyArchive(w, body, limits)
	})
}

func copyArchive(w io.Writer, body io.Reader, limits archiveLimits) error {
	dst := cmdutil.NewErrWriter(w)
	n, err := io.Copy(dst, io.LimitReader(body, limits.archiveBytes+1))
	switch {
	case dst.Err() != nil:
		return cmdutil.WriteError(dst.Err(), "the log archive")
	case err != nil:
		return fjoerr.Wrap(fjoerr.KindUnavailable, err, "download the log archive")
	case n > limits.archiveBytes:
		return fjoerr.New(fjoerr.KindGeneral, "the log archive is larger than %s", formatLimit(limits.archiveBytes))
	}
	return nil
}

// unpackLogArchive downloads the ZIP into a temporary file inside dir, checks
// every entry before it writes anything, and saves one file per job. The
// entry names come from the server and are not trusted. It returns the number
// of files written.
func unpackLogArchive(body io.Reader, dir string, existing cmdutil.ExistingFile, limits archiveLimits) (written int, err error) {
	root, err := cmdutil.OpenSaveRoot(dir)
	if err != nil {
		return 0, err
	}
	defer func() { err = fjoerr.JoinCleanup(err, root.Close()) }()
	archive, cleanup, err := stageArchive(root, body, limits)
	if err != nil {
		return 0, err
	}
	defer func() { err = fjoerr.JoinCleanup(err, cleanup()) }()
	reader, err := openLogArchive(archive)
	if err != nil {
		return 0, err
	}
	if err := checkEntries(reader.File, runtime.GOOS == "windows", limits); err != nil {
		return 0, err
	}
	if err := cmdutil.CheckTargets(root, entryNames(reader.File), existing); err != nil {
		return 0, err
	}
	budget := limits.unpackedBytes
	for _, entry := range reader.File {
		saved, used, err := unpackEntry(root, entry, existing, budget, limits)
		if err != nil {
			return written, err
		}
		budget -= used
		if saved {
			written++
		}
	}
	return written, nil
}

// stageArchive copies the stream into a temporary file of root and returns
// it with the function that removes it.
func stageArchive(root *os.Root, body io.Reader, limits archiveLimits) (*os.File, func() error, error) {
	name, err := cmdutil.TemporaryName()
	if err != nil {
		return nil, nil, err
	}
	file, err := root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, nil, fjoerr.Wrap(fjoerr.KindGeneral, err, "create a temporary file for the log archive")
	}
	cleanup := func() error {
		return errors.Join(file.Close(), root.Remove(name))
	}
	if err := copyArchive(file, body, limits); err != nil {
		return nil, nil, fjoerr.JoinCleanup(err, cleanup())
	}
	return file, cleanup, nil
}

func openLogArchive(file *os.File) (*zip.Reader, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, fjoerr.Wrap(fjoerr.KindGeneral, err, "read the log archive")
	}
	reader, err := zip.NewReader(file, info.Size())
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, fjoerr.Wrap(fjoerr.KindGeneral, err, "the server sent an invalid log archive")
	}
	if reader == nil {
		return nil, fjoerr.New(fjoerr.KindGeneral, "the server sent an unsafe log archive")
	}
	return reader, nil
}

func entryNames(files []*zip.File) []string {
	names := make([]string, 0, len(files))
	for _, entry := range files {
		names = append(names, entry.Name)
	}
	return names
}

// checkEntries rejects an archive with too many entries, entries that are not
// plain files with a plain file name (no path, so no "..", absolute path or
// directory), names that repeat or differ only in case (they would be one
// file on macOS and Windows), or a declared size above the limit.
func checkEntries(files []*zip.File, windows bool, limits archiveLimits) error {
	if len(files) > limits.entries {
		return fjoerr.New(fjoerr.KindGeneral, "the log archive has %d files, more than the limit of %d", len(files), limits.entries)
	}
	seen := make(map[string]bool, len(files))
	var declared int64
	for _, entry := range files {
		if err := cmdutil.SafeFileName(entry.Name, windows); err != nil {
			return err
		}
		if entry.Mode()&fs.ModeType != 0 {
			return fjoerr.New(fjoerr.KindGeneral, "refusing to unpack %q: it is not a regular file", entry.Name)
		}
		key := strings.ToLower(entry.Name)
		if seen[key] {
			return fjoerr.New(fjoerr.KindGeneral, "the log archive holds %q twice", entry.Name)
		}
		seen[key] = true
		if entry.UncompressedSize64 > math.MaxInt64 {
			return fjoerr.New(fjoerr.KindGeneral, "the logs would unpack to more than %s", formatLimit(limits.unpackedBytes))
		}
		declared += int64(entry.UncompressedSize64)
		if declared > limits.unpackedBytes || declared < 0 {
			return fjoerr.New(fjoerr.KindGeneral, "the logs would unpack to more than %s", formatLimit(limits.unpackedBytes))
		}
	}
	return nil
}

// unpackEntry saves one entry and reports the bytes it really wrote: the
// size in the archive header is not trusted, only the limit on the stream.
func unpackEntry(root *os.Root, entry *zip.File, existing cmdutil.ExistingFile, budget int64, limits archiveLimits) (saved bool, used int64, err error) {
	source, err := entry.Open()
	if err != nil {
		return false, 0, fjoerr.Wrap(fjoerr.KindGeneral, err, "read %s from the log archive", output.Sanitize(entry.Name))
	}
	defer func() { err = fjoerr.JoinCleanup(err, source.Close()) }()
	saved, err = cmdutil.SaveFileIn(root, entry.Name, existing, func(w io.Writer) error {
		dst := cmdutil.NewErrWriter(w)
		n, copyErr := io.Copy(dst, io.LimitReader(source, budget+1))
		used = n
		switch {
		case dst.Err() != nil:
			return cmdutil.WriteError(dst.Err(), entry.Name)
		case copyErr != nil:
			return fjoerr.Wrap(fjoerr.KindGeneral, copyErr, "unpack %s", output.Sanitize(entry.Name))
		case n > budget:
			return fjoerr.New(fjoerr.KindGeneral, "the logs unpack to more than %s", formatLimit(limits.unpackedBytes))
		}
		return nil
	})
	return saved, used, err
}

func logArchiveName(runID int64) string { return fmt.Sprintf("run-%d-logs.zip", runID) }

func formatLimit(bytes int64) string {
	if bytes >= 1<<20 {
		return fmt.Sprintf("%d MiB", bytes>>20)
	}
	return fmt.Sprintf("%d bytes", bytes)
}
