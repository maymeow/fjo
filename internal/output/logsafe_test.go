package output

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func filterLog(t *testing.T, keepColor bool, chunks ...string) string {
	t.Helper()
	var out bytes.Buffer
	w := NewLogWriter(&out, keepColor)
	for _, c := range chunks {
		if _, err := w.Write([]byte(c)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestLogWriterKeepsOrdinaryText(t *testing.T) {
	text := "build ok\tdone\nščťž ✓ 日本語 😀\n"
	if got := filterLog(t, true, text); got != text {
		t.Errorf("got %q", got)
	}
}

func TestLogWriterNeutralisesControls(t *testing.T) {
	cases := map[string]string{
		"title \x1b]0;pwned\x07 end":       "title ^[]0;pwned^G end",
		"clipboard \x1b]52;c;ZXZpbA==\x07": "clipboard ^[]52;c;ZXZpbA==^G",
		"clear \x1b[2J home \x1b[H":        "clear ^[[2J home ^[[H",
		"cursor \x1b[10;5H":                "cursor ^[[10;5H",
		"progress\rline":                   "progress^Mline",
		"nul\x00 del\x7f bell\a":           "nul^@ del^? bell^G",
		"c1 \u0085 and \u009b[2J":          "c1 � and �[2J",
		"lone \x9b byte":                   "lone � byte",
		"\xe2\n\x9b[2J":                    "\xe2\n�[2J",
		"\xe2\x1b[m\x9b":                   "\xe2\x1b[m�",
		"\xe2\t\x9b":                       "\xe2\t�",
		"\xc2\n\x9b":                       "\xc2\n�",
	}
	for in, want := range cases {
		if got := filterLog(t, true, in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestLogWriterColors(t *testing.T) {
	in := "\x1b[32mok\x1b[0m \x1b[1;31mfail\x1b[m"
	if got := filterLog(t, true, in); got != in {
		t.Errorf("colors changed: %q", got)
	}
	if got := filterLog(t, false, in); got != "ok fail" {
		t.Errorf("colors kept without color support: %q", got)
	}
}

func TestLogWriterRejectsLongSequences(t *testing.T) {
	in := "\x1b[" + strings.Repeat("1;", 40) + "m"
	got := filterLog(t, true, in)
	if strings.Contains(got, "\x1b") {
		t.Errorf("an overlong sequence passed through: %q", got)
	}
}

func TestLogWriterHandlesSequencesSplitAcrossWrites(t *testing.T) {
	in := "a\x1b[32mgreen\x1b[0mb \x1b]52;c;x\x07 \xc2\x85 \xe2\x9c\x93"
	want := filterLog(t, true, in)
	for split := 1; split < len(in); split++ {
		if got := filterLog(t, true, in[:split], in[split:]); got != want {
			t.Fatalf("split at %d: %q, want %q", split, got, want)
		}
	}
	chunks := make([]string, 0, len(in))
	for j := 0; j < len(in); j++ {
		chunks = append(chunks, in[j:j+1])
	}
	if got := filterLog(t, true, chunks...); got != want {
		t.Fatalf("byte by byte: %q, want %q", got, want)
	}
}

func TestLogWriterFlushesHeldBytesOnClose(t *testing.T) {
	cases := map[string]string{
		"end\x1b":      "end^[",
		"end\x1b[12":   "end^[[12",
		"end\xc2":      "end�",
		"end\x1b[32m":  "end\x1b[32m",
		"é at the end": "é at the end",
	}
	for in, want := range cases {
		if got := filterLog(t, true, in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

type failAfter struct{ n int }

func (f *failAfter) Write(p []byte) (int, error) {
	f.n--
	if f.n < 0 {
		return 0, io.ErrClosedPipe
	}
	return len(p), nil
}

func TestLogWriterReportsWriteErrors(t *testing.T) {
	w := NewLogWriter(&failAfter{n: 1}, true)
	if _, err := w.Write([]byte("one")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("two")); err == nil {
		t.Fatal("the write error was swallowed")
	}
}
