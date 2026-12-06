package run

import (
	"bytes"
	"context"
	"io"
	"runtime"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/build"
	"github.com/maymeow/fjo/internal/iostreams"
)

// logLines produces size bytes of log text from one reused buffer, so the
// source of a test never holds the log either.
type logLines struct {
	left int
	line []byte
}

func (l *logLines) Read(p []byte) (int, error) {
	if l.left <= 0 {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && l.left > 0 {
		c := copy(p[n:], l.line)
		c = min(c, l.left)
		n += c
		l.left -= c
	}
	return n, nil
}

type countingWriter struct{ n int64 }

func (c *countingWriter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	return len(p), nil
}

func TestStreamLogDoesNotBufferTheLog(t *testing.T) {
	const size = 64 << 20
	line := []byte("2026-12-05T10:00:05Z \x1b[32mstep output\x1b[0m with some text to fill the line up a bit\n")
	for _, tty := range []bool{false, true} {
		streams, _, _, _ := iostreams.Test()
		out := &countingWriter{}
		streams.Out = out
		streams.SetTTY(false, tty, false)
		f := app.New(streams, func(string) string { return "" }, build.Info{Version: "test"})

		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		if err := streamLog(context.Background(), f, &logLines{left: size, line: line}); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)

		if out.n < size {
			t.Errorf("tty=%v: wrote %d of %d bytes", tty, out.n, size)
		}
		if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 2<<20 {
			t.Errorf("tty=%v: streaming %d MiB allocated %d MiB", tty, size>>20, allocated>>20)
		}
	}
}

func TestStreamLogPassesBytesThroughOffATerminal(t *testing.T) {
	streams, _, out, _ := iostreams.Test()
	f := app.New(streams, func(string) string { return "" }, build.Info{Version: "test"})
	raw := "\x1b[32mgreen\x1b[0m \x1b]52;c;ZXZpbA==\x07 end\n"
	if err := streamLog(context.Background(), f, strings.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), []byte(raw)) {
		t.Errorf("a redirected log was changed: %q", out.Bytes())
	}
}
