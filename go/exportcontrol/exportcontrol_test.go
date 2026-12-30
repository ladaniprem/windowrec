package exportcontrol

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func testDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	return dir
}

func onlyEntry(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected exactly 1 entry in %s, got %d", dir, len(entries))
	}
	return entries[0].Name()
}

func TestCancellationBeforeRenderingNeverOpensOutput(t *testing.T) {
	dir := testDir(t)
	control := New()
	if !control.Cancel() {
		t.Fatal("first cancel must succeed")
	}
	_, err := WithStagedOutput(filepath.Join(dir, "out.gif"), control, func(*os.File, string) (struct{}, error) {
		t.Fatal("cancelled job must not render")
		return struct{}{}, nil
	})
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("err = %v, want ErrCancelled", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("dir not empty: %v", entries)
	}
}

func TestStagedOutputKeepsTargetExtension(t *testing.T) {
	dir := testDir(t)
	control := New()
	target := filepath.Join(dir, "out.mp4")
	_, err := WithStagedOutput(target, control, func(f *os.File, staged string) (struct{}, error) {
		if filepath.Ext(staged) != ".mp4" {
			t.Errorf("staged = %s, want .mp4 extension", staged)
		}
		return struct{}{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if onlyEntry(t, dir) != "out.mp4" {
		t.Fatal("target not published")
	}
}

func TestCancellationDiscardsPartialOutputAndPreservesDestination(t *testing.T) {
	dir := testDir(t)
	target := filepath.Join(dir, "out.gif")
	if err := os.WriteFile(target, []byte("original GIF"), 0o644); err != nil {
		t.Fatal(err)
	}
	control := New()
	_, err := WithStagedOutput(target, control, func(f *os.File, _ string) (int, error) {
		if _, err := f.WriteString("partial replacement"); err != nil {
			return 0, err
		}
		if !control.Cancel() {
			t.Error("cancel must succeed while running")
		}
		// Even a renderer that has just completed cannot publish now.
		return 42, nil
	})
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("err = %v, want ErrCancelled", err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "original GIF" {
		t.Fatalf("destination changed: %q", got)
	}
	if onlyEntry(t, dir) != "out.gif" {
		t.Fatal("partial file left behind")
	}
}

func TestSuccessfulPublicationReplacesDestinationAndRejectsLateCancel(t *testing.T) {
	dir := testDir(t)
	target := filepath.Join(dir, "out.gif")
	if err := os.WriteFile(target, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	control := New()
	stats, err := WithStagedOutput(target, control, func(f *os.File, _ string) (int, error) {
		if _, err := f.WriteString("finished GIF"); err != nil {
			return 0, err
		}
		return 7, nil
	})
	if err != nil || stats != 7 {
		t.Fatalf("stats=%d err=%v", stats, err)
	}
	if control.Cancel() {
		t.Fatal("late cancel must be rejected after publication")
	}
	got, _ := os.ReadFile(target)
	if string(got) != "finished GIF" {
		t.Fatalf("destination = %q", got)
	}
	if onlyEntry(t, dir) != "out.gif" {
		t.Fatal("staging left behind")
	}
}

func TestRenderFailureIsNotMisreportedAsCancellation(t *testing.T) {
	dir := testDir(t)
	target := filepath.Join(dir, "out.gif")
	control := New()
	_, err := WithStagedOutput(target, control, func(f *os.File, _ string) (struct{}, error) {
		if _, err := f.WriteString("partial"); err != nil {
			return struct{}{}, err
		}
		control.Cancel()
		return struct{}{}, errors.New("encoder failed")
	})
	if err == nil || err.Error() != "encoder failed" {
		t.Fatalf("err = %v, want encoder failed", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("staging not cleaned: %v", entries)
	}
}

func TestPublicationFailureCleansUpStaging(t *testing.T) {
	dir := testDir(t)
	target := filepath.Join(dir, "destination-directory")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := WithStagedOutput(target, New(), func(f *os.File, _ string) (struct{}, error) {
		if _, err := f.WriteString("finished GIF"); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, nil
	})
	if err == nil {
		t.Fatal("renaming a file onto a directory must fail")
	}
	if fi, statErr := os.Stat(target); statErr != nil || !fi.IsDir() {
		t.Fatal("destination directory lost")
	}
	if onlyEntry(t, dir) != "destination-directory" {
		t.Fatal("staging left behind")
	}
}
