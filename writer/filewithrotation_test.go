package writer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/projectdiscovery/gologger/levels"
)

func newTestFWR(t *testing.T) (*FileWithRotation, string) {
	t.Helper()
	dir := t.TempDir()
	fwr, err := NewFileWithRotation(&FileWithRotationOptions{
		Location: dir,
		FileName: "test.log",
	})
	if err != nil {
		t.Fatalf("NewFileWithRotation: %v", err)
	}
	return fwr, filepath.Join(dir, "test.log")
}

func TestFileWithRotation_WriteDefault(t *testing.T) {
	fwr, path := newTestFWR(t)
	fwr.Write([]byte("hello"), levels.LevelInfo)
	fwr.Close()

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.HasPrefix(string(got), "hello") {
		t.Errorf("log content = %q, want prefix %q", got, "hello")
	}
	if !strings.HasSuffix(string(got), "\n") {
		t.Errorf("log content not newline terminated: %q", got)
	}
}

func TestFileWithRotation_WriteSilent(t *testing.T) {
	fwr, path := newTestFWR(t)
	fwr.Write([]byte("silent"), levels.LevelSilent)
	fwr.Close()

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != "silent\n" {
		t.Errorf("log content = %q, want %q", got, "silent\n")
	}
}

func TestFileWithRotation_MissingDirIsCreated(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "logs")
	fwr, err := NewFileWithRotation(&FileWithRotationOptions{
		Location: dir,
		FileName: "test.log",
	})
	if err != nil {
		t.Fatalf("NewFileWithRotation should create nested dirs: %v", err)
	}
	defer fwr.Close()

	if _, err := os.Stat(dir); err != nil {
		t.Errorf("expected dir %q to be created: %v", dir, err)
	}
}

func newTestRotationWriter(t *testing.T, rotateEachHour, rotateEachDay bool) *FileWithRotation {
	t.Helper()
	dir := t.TempDir()
	fwr, err := NewFileWithRotation(&FileWithRotationOptions{
		Location:         dir,
		FileName:         "test.log",
		BackupTimeFormat: "2006-01-02T15-04-05",
		RotateEachHour:   rotateEachHour,
		RotateEachDay:    rotateEachDay,
	})
	if err != nil {
		t.Fatalf("NewFileWithRotation: %v", err)
	}
	if _, err := fwr.logFile.WriteString("some log line\n"); err != nil {
		t.Fatalf("could not write log line: %v", err)
	}
	return fwr
}

func rotatedFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("could not read log dir: %v", err)
	}
	var rotated []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "test.") && entry.Name() != "test.log" {
			rotated = append(rotated, entry.Name())
		}
	}
	return rotated
}

func TestFileWithRotation_HourlyRotationAcrossMidnight(t *testing.T) {
	fwr := newTestRotationWriter(t, true, false)
	defer fwr.Close()

	// log file last rotated yesterday at 23:00 local time, now past
	// midnight: hourly rotation must still kick in
	now := time.Now()
	yesterday := now.AddDate(0, 0, -1)
	fwr.logfileTime = time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), 23, 0, 0, 0, time.Local)
	fwr.checkAndRotate()

	if rotated := rotatedFiles(t, fwr.options.Location); len(rotated) == 0 {
		t.Errorf("expected log rotation after midnight with RotateEachHour, found no rotated file")
	}
}

func TestFileWithRotation_HourlyRotationSameDay(t *testing.T) {
	fwr := newTestRotationWriter(t, true, false)
	defer fwr.Close()

	// same day, previous hour: rotates
	fwr.logfileTime = time.Now().Add(-time.Hour)
	fwr.checkAndRotate()
	if rotated := rotatedFiles(t, fwr.options.Location); len(rotated) == 0 {
		t.Errorf("expected log rotation for a previous hour of the same day, found no rotated file")
	}
}

func TestFileWithRotation_HourlyRotationSameHourNoop(t *testing.T) {
	fwr := newTestRotationWriter(t, true, false)
	defer fwr.Close()

	// same hour: no rotation
	fwr.logfileTime = time.Now()
	fwr.checkAndRotate()
	if rotated := rotatedFiles(t, fwr.options.Location); len(rotated) != 0 {
		t.Errorf("expected no rotation within the same hour, found %v", rotated)
	}
}

func TestFileWithRotation_DailyRotationSameDayOfMonth(t *testing.T) {
	fwr := newTestRotationWriter(t, false, true)
	defer fwr.Close()

	// log file last rotated exactly one month ago: same day-of-month,
	// different month - daily rotation must still kick in
	fwr.logfileTime = time.Now().AddDate(0, -1, 0)
	fwr.checkAndRotate()

	if rotated := rotatedFiles(t, fwr.options.Location); len(rotated) == 0 {
		t.Errorf("expected log rotation for same day-of-month in a different month with RotateEachDay, found no rotated file")
	}
}
