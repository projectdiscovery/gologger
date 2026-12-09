package gologger

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/projectdiscovery/gologger/formatter"
	"github.com/projectdiscovery/gologger/levels"
)

type bufferWriter struct{ b *bytes.Buffer }

func (w bufferWriter) Write(data []byte, level levels.Level) {
	w.b.Write(data)
	w.b.WriteString("\n")
}

func newTestLogger(buf *bytes.Buffer) *Logger {
	l := &Logger{}
	l.SetMaxLevel(levels.LevelVerbose)
	l.SetFormatter(formatter.NewCLI(true))
	l.SetWriter(bufferWriter{buf})
	return l
}

type upperValuer struct{ s string }

func (u upperValuer) LogValue() slog.Value { return slog.StringValue(strings.ToUpper(u.s)) }

// The slog.Handler contract requires resolving LogValuer attributes before
// formatting. They used to be dumped as Go structs ("{hello}") instead of
// their resolved value ("HELLO").
func TestLogValuerAttrsAreResolved(t *testing.T) {
	var buf bytes.Buffer
	h := slog.New(newTestLogger(&buf))
	h.LogAttrs(context.Background(), slog.LevelInfo, "msg", slog.Any("k", upperValuer{"hello"}))
	if !strings.Contains(buf.String(), "k=HELLO") {
		t.Fatalf("LogValuer attr not resolved: %q", buf.String())
	}
}

// The slog.Handler contract requires group attributes to be flattened with
// qualified keys. A group used to render as a "[group:...]" blob.
func TestGroupAttrsAreFlattened(t *testing.T) {
	var buf bytes.Buffer
	h := slog.New(newTestLogger(&buf)).WithGroup("g")
	h.Info("msg", slog.Group("inner", slog.String("k", "v")))
	out := buf.String()
	if strings.Contains(out, "[group:") || !strings.Contains(out, "g.inner.k=v") {
		t.Fatalf("group attr not flattened: %q", out)
	}

	// a group with an empty key inlines its attributes without a prefix
	buf.Reset()
	h2 := slog.New(newTestLogger(&buf))
	h2.Info("msg", slog.Group("", slog.String("k2", "v2")))
	if out := buf.String(); !strings.Contains(out, "k2=v2") {
		t.Fatalf("empty-key group not inlined: %q", out)
	}
}
