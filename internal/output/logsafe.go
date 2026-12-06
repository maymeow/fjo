package output

import (
	"io"
)

// utf8 and escape bytes the log filter reacts to.
const (
	byteESC      = 0x1b
	byteC2       = 0xc2
	maxSGRLength = 32
)

type logState uint8

const (
	logText logState = iota
	logEscape
	logCSI
)

// LogWriter makes untrusted log text safe to print to a terminal. Like
// Sanitize it turns control characters into caret notation and C1 controls
// into U+FFFD, but it works on a byte stream of any size. Color sequences
// (ESC [ digits and semicolons m) pass through when keepColor is set and are
// dropped otherwise; every other escape sequence is printed as visible text,
// so a workflow log cannot write to the clipboard or move the cursor.
// Call Close after the last Write.
type LogWriter struct {
	w         io.Writer
	keepColor bool
	state     logState
	csi       []byte
	pendingC2 bool
	trailing  int
	out       []byte
}

// NewLogWriter wraps w.
func NewLogWriter(w io.Writer, keepColor bool) *LogWriter {
	return &LogWriter{w: w, keepColor: keepColor}
}

// Write filters p and writes the result to the wrapped writer. It reports
// len(p) on success so io.Copy sees the input as consumed.
func (l *LogWriter) Write(p []byte) (int, error) {
	l.out = l.out[:0]
	for _, b := range p {
		l.feed(b)
	}
	if err := l.flush(); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Close writes whatever the filter still holds back at the end of the
// stream. It does not close the wrapped writer.
func (l *LogWriter) Close() error {
	l.out = l.out[:0]
	switch l.state {
	case logEscape:
		l.out = append(l.out, '^', '[')
	case logCSI:
		l.out = append(l.out, '^', '[', '[')
		l.out = append(l.out, l.csi...)
	}
	if l.pendingC2 {
		l.out = append(l.out, replacementRune...)
	}
	l.state, l.pendingC2, l.trailing, l.csi = logText, false, 0, l.csi[:0]
	return l.flush()
}

var replacementRune = []byte("\xef\xbf\xbd")

func (l *LogWriter) flush() error {
	if len(l.out) == 0 {
		return nil
	}
	_, err := l.w.Write(l.out)
	return err
}

func (l *LogWriter) feed(b byte) {
	switch l.state {
	case logEscape:
		l.afterEscape(b)
	case logCSI:
		l.insideCSI(b)
	default:
		l.text(b)
	}
}

func (l *LogWriter) afterEscape(b byte) {
	if b == '[' {
		l.state = logCSI
		l.csi = l.csi[:0]
		return
	}
	l.out = append(l.out, '^', '[')
	l.state = logText
	l.text(b)
}

func (l *LogWriter) insideCSI(b byte) {
	switch {
	case b >= '0' && b <= '9' || b == ';':
		if len(l.csi) < maxSGRLength {
			l.csi = append(l.csi, b)
			return
		}
	case b == 'm':
		if l.keepColor {
			l.out = append(l.out, byteESC, '[')
			l.out = append(l.out, l.csi...)
			l.out = append(l.out, 'm')
		}
		l.state = logText
		return
	}
	l.out = append(l.out, '^', '[', '[')
	l.out = append(l.out, l.csi...)
	l.state = logText
	l.text(b)
}

func (l *LogWriter) text(b byte) {
	if l.pendingC2 {
		l.pendingC2 = false
		if b >= 0x80 && b <= 0x9f {
			l.out = append(l.out, replacementRune...)
			return
		}
		l.out = append(l.out, byteC2)
		l.trailing = 1
	}
	if b < 0x80 {
		l.trailing = 0
	}
	switch {
	case b == byteESC:
		l.state = logEscape
	case b == '\t' || b == '\n':
		l.out = append(l.out, b)
	case b < 0x20:
		l.out = append(l.out, '^', b+0x40)
	case b == 0x7f:
		l.out = append(l.out, '^', '?')
	case b == byteC2:
		l.pendingC2 = true
		l.trailing = 0
	case b >= 0xc3:
		l.out = append(l.out, b)
		l.trailing = leadLength(b)
	case b >= 0x80 && b <= 0xbf:
		l.continuation(b)
	default:
		l.out = append(l.out, b)
		l.trailing = 0
	}
}

func (l *LogWriter) continuation(b byte) {
	switch {
	case l.trailing > 0:
		l.out = append(l.out, b)
		l.trailing--
	case b <= 0x9f:
		l.out = append(l.out, replacementRune...)
	default:
		l.out = append(l.out, b)
	}
}

// leadLength is the number of continuation bytes that follow a UTF-8 lead
// byte of 0xc3 or above.
func leadLength(b byte) int {
	switch {
	case b < 0xe0:
		return 1
	case b < 0xf0:
		return 2
	case b < 0xf5:
		return 3
	}
	return 0
}
