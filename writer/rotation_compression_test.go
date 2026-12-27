package writer

import (
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/projectdiscovery/gologger/levels"
)

type observedCompression struct {
	dir      string
	closeErr error
	events   chan compressionEvent
}

type compressionEvent struct {
	originals []string
}

type observedCompressionWriter struct {
	*gzip.Writer
	c observedCompression
}

func (c observedCompression) Extension() string { return ".gz" }

func (c observedCompression) OpenWriter(w io.Writer) (io.WriteCloser, error) {
	return &observedCompressionWriter{Writer: gzip.NewWriter(w), c: c}, nil
}

func (w *observedCompressionWriter) Close() error {
	originals, _ := filepath.Glob(filepath.Join(w.c.dir, "test.*.log"))
	var err error
	if w.c.closeErr != nil {
		err = w.c.closeErr
	} else {
		err = w.Writer.Close()
	}
	select {
	case w.c.events <- compressionEvent{originals: originals}:
	default:
	}
	return err
}

func TestRotationCompressionFinalizesBeforeRemovingOriginal(t *testing.T) {
	for _, fail := range []bool{false, true} {
		name := "success"
		if fail {
			name = "close error"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			c := observedCompression{dir: dir, events: make(chan compressionEvent, 1)}
			if fail {
				c.closeErr = errors.New("could not finalize compressed log")
			}
			fwr, err := NewFileWithRotation(&FileWithRotationOptions{
				Location:         dir,
				FileName:         "test.log",
				BackupTimeFormat: "2006-01-02T15-04-05",
				RotationInterval: time.Nanosecond,
				Compress:         true,
				ArchiveFormat:    c,
			})
			if err != nil {
				t.Fatal(err)
			}
			defer fwr.Close()

			fwr.Write([]byte("important log line"), levels.LevelInfo)
			fwr.logfileTime = time.Now().Add(-time.Hour)
			fwr.checkAndRotate()

			var event compressionEvent
			select {
			case event = <-c.events:
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for compression to finish")
			}

			if fail {
				if len(event.originals) != 1 {
					t.Fatalf("expected the uncompressed log to be kept when finalizing compression fails, found %v", event.originals)
				}
				deadline := time.Now().Add(5 * time.Second)
				for {
					archives, _ := filepath.Glob(filepath.Join(dir, "*.gz"))
					if len(archives) == 0 {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("incomplete compressed log was not removed")
					}
					time.Sleep(10 * time.Millisecond)
				}
				originals, _ := filepath.Glob(filepath.Join(dir, "test.*.log"))
				if len(originals) != 1 {
					t.Fatalf("expected the uncompressed log to be kept after a compression error, found %v", originals)
				}
				got, err := os.ReadFile(originals[0])
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != "important log line\n" {
					t.Errorf("uncompressed log = %q, want %q", got, "important log line\n")
				}
				return
			}

			if len(event.originals) != 1 {
				t.Errorf("expected the uncompressed log to exist until compression is finalized, found %v", event.originals)
			}
			deadline := time.Now().Add(5 * time.Second)
			for {
				originals, _ := filepath.Glob(filepath.Join(dir, "test.*.log"))
				if len(originals) == 0 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("uncompressed log was not removed after successful compression: %v", originals)
				}
				time.Sleep(10 * time.Millisecond)
			}
			archives, _ := filepath.Glob(filepath.Join(dir, "*.gz"))
			if len(archives) != 1 {
				t.Fatalf("expected one compressed log, found %v", archives)
			}
			f, err := os.Open(archives[0])
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = f.Close() }()
			r, err := gzip.NewReader(f)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = r.Close() }()
			got, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != "important log line\n" {
				t.Errorf("compressed log = %q, want %q", got, "important log line\n")
			}
		})
	}
}
