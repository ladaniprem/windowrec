package textfonts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoFontsDir() string { return filepath.Join("..", "..", "public", "fonts") }

func TestOnlyFontFilesOfDirectoryAreRegistered(t *testing.T) {
	dir := repoFontsDir()
	if _, err := os.Stat(dir); err != nil {
		t.Skip("public/fonts not present")
	}
	files := FontFilesIn(dir)
	if len(files) != 12 {
		t.Fatalf("want 12 embedded font files (6 families x regular/bold), got %d: %v", len(files), files)
	}
	for _, f := range files {
		if !strings.EqualFold(filepath.Ext(f), ".ttf") {
			t.Errorf("unexpected non-ttf font file: %s", f)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	licences := 0
	for _, e := range entries {
		if strings.EqualFold(filepath.Ext(e.Name()), ".txt") {
			licences++
		}
	}
	if licences != 6 {
		t.Errorf("want 6 licence files next to fonts, got %d", licences)
	}
}

func TestMissingDirectoryMeansSystemFontsNotFailure(t *testing.T) {
	if files := FontFilesIn(filepath.Join("/definitely", "not", "a", "fonts", "dir")); len(files) != 0 {
		t.Fatalf("missing dir must yield no files, got %v", files)
	}
}

func TestEmbeddedFontFilesReadsEnv(t *testing.T) {
	dir := repoFontsDir()
	if _, err := os.Stat(dir); err != nil {
		t.Skip("public/fonts not present")
	}
	t.Setenv(FontsDirEnv, dir)
	if got := EmbeddedFontFiles(); len(got) != 12 {
		t.Fatalf("want 12 files from env dir, got %d", len(got))
	}
}
