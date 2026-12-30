package exportcontrol

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWithValidatedMP4OutputRejectsInvalidBeforePublication(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "out.mp4")
	if err := os.WriteFile(target, []byte("previous export"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := WithValidatedMP4Output(target, New(), func(f *os.File, _ string) (int, error) {
		if _, err := f.WriteString("not an MP4"); err != nil {
			return 0, err
		}
		return 1, nil
	}, func(staged string) error {
		return errors.New("no displayable frame")
	})
	if err == nil || !strings.Contains(err.Error(), "validating exported video") {
		t.Fatalf("err = %v want validation failure", err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "previous export" {
		t.Errorf("destination changed: %q", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "out.mp4" {
		t.Errorf("staging left behind: %v", entries)
	}
}

func TestWithValidatedMP4OutputCancellationBeforeValidatePreservesDest(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "out.mp4")
	if err := os.WriteFile(target, []byte("previous export"), 0o600); err != nil {
		t.Fatal(err)
	}
	control := New()
	validateCalled := false
	_, err := WithValidatedMP4Output(target, control, func(f *os.File, _ string) (int, error) {
		_, _ = f.WriteString("not an MP4")
		if !control.Cancel() {
			t.Error("cancel should succeed before commit")
		}
		return 1, nil
	}, func(staged string) error {
		validateCalled = true
		return nil
	})
	if !errors.Is(err, ErrCancelled) {
		t.Errorf("err = %v want ErrCancelled", err)
	}
	if validateCalled {
		t.Error("validation must not run after cancellation")
	}
	got, _ := os.ReadFile(target)
	if string(got) != "previous export" {
		t.Errorf("destination changed: %q", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("staging left behind: %v", entries)
	}
}

func TestWithValidatedMP4OutputSuccessAndNoValidator(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "out.mp4")
	control := New()
	stats, err := WithValidatedMP4Output(target, control, func(f *os.File, _ string) (int, error) {
		if _, err := f.WriteString("finished mp4"); err != nil {
			return 0, err
		}
		return 7, nil
	}, func(staged string) error {
		data, err := os.ReadFile(staged)
		if err != nil || string(data) != "finished mp4" {
			t.Errorf("validator read staged = %q err=%v", data, err)
		}
		return nil
	})
	if err != nil || stats != 7 {
		t.Fatalf("stats=%v err=%v", stats, err)
	}
	if control.Cancel() {
		t.Error("late cancel must fail after publication")
	}
	got, _ := os.ReadFile(target)
	if string(got) != "finished mp4" {
		t.Errorf("published content = %q", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("staging left behind: %v", entries)
	}
	// Existing render failure still reported as itself, not validation.
	target2 := filepath.Join(dir, "out2.mp4")
	renderErr := errors.New("encoder failed")
	_, err = WithValidatedMP4Output(target2, New(), func(f *os.File, _ string) (int, error) {
		_, _ = f.WriteString("partial")
		return 0, renderErr
	}, func(string) error { return nil })
	if !errors.Is(err, renderErr) {
		t.Errorf("render error = %v want %v", err, renderErr)
	}
	if _, err := os.Stat(target2); !os.IsNotExist(err) {
		t.Error("failed render must not create target")
	}
	// Publication failure (target is a directory) cleans staging.
	dirTarget := filepath.Join(t.TempDir(), "destination-directory")
	if err := os.Mkdir(dirTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = WithValidatedMP4Output(dirTarget, New(), func(f *os.File, _ string) (int, error) {
		_, _ = f.WriteString("finished")
		return 1, nil
	}, func(string) error { return nil })
	if err == nil {
		t.Error("publishing over a directory must fail")
	}
	entries, _ = os.ReadDir(filepath.Dir(dirTarget))
	if len(entries) != 1 {
		t.Errorf("failed publication left staging: %v", entries)
	}
	// Missing validator is an explicit validation error.
	_, err = WithValidatedMP4Output(filepath.Join(t.TempDir(), "x.mp4"), New(), func(f *os.File, _ string) (int, error) {
		return 1, nil
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "validating exported video") {
		t.Errorf("nil validator err = %v", err)
	}
}

func TestPublicationKeepsReplacedMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX mode test")
	}
	for _, mode := range []os.FileMode{0o600, 0o640, 0o664, 0o666, 0o755} {
		dir := t.TempDir()
		target := filepath.Join(dir, "out.gif")
		if err := os.WriteFile(target, []byte("original"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(target, mode); err != nil {
			t.Fatal(err)
		}
		if _, err := WithStagedOutput(target, New(), func(f *os.File, _ string) (int, error) {
			_, _ = f.WriteString("finished GIF")
			return 1, nil
		}); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != mode {
			t.Errorf("replaced mode %o, got %o", mode, info.Mode().Perm())
		}
	}
}
