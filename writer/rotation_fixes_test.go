package writer

import (
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// Custom options with Rotate enabled used to panic: rotationcheck is
// unexported and only initialised on DefaultFileWithRotationOptions, so
// time.NewTicker received a zero interval. A default must apply.
func TestNewFileWithRotationCustomOptionsRotate(t *testing.T) {
	opts := &FileWithRotationOptions{
		Location: filepath.Join(t.TempDir(), "logs"),
		Rotate:   true,
		FileName: "test.log",
		MaxSize:  1,
	}
	w, err := NewFileWithRotation(opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	w.Close()
}

// checkAndRotate read w.logFile and w.logfileTime without the mutex while a
// concurrent rotation rewrote them. Detectable with -race.
func TestCheckAndRotateConcurrent(t *testing.T) {
	opts := DefaultFileWithRotationOptions
	opts.Location = filepath.Join(t.TempDir(), "logs")
	opts.FileName = "race.log"
	opts.Rotate = false // drive checkAndRotate directly
	opts.RotationInterval = time.Nanosecond
	opts.Compress = false
	w, err := NewFileWithRotation(&opts)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				w.checkAndRotate()
			}
		}()
	}
	wg.Wait()
	w.Close()
}
