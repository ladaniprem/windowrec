// Package textfonts ports crates/compositor/src/text_fonts.rs: the fonts the
// app ships for captions and annotations, and only those.
//
// The files live in public/fonts. The app sets WINDOWREC_FONTS_DIR to that
// folder before loading the addon, and each text backend loads them for the
// current process only without installing anything. Without the variable
// (POC, addon loaded outside the app) the list is empty and text uses system
// fonts.
package textfonts

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FontsDirEnv is set by the app: the folder of the embedded fonts.
const FontsDirEnv = "WINDOWREC_FONTS_DIR"

// EmbeddedFontFiles returns the embedded font files, or none when the app did
// not point at their folder.
func EmbeddedFontFiles() []string {
	dir, ok := os.LookupEnv(FontsDirEnv)
	if !ok {
		return nil
	}
	return FontFilesIn(dir)
}

// FontFilesIn returns the .ttf and .otf files of dir, sorted. The folder also
// carries OFL licence files, which are not fonts. An unreadable folder yields
// an empty list: system fonts are better than no text at all.
func FontFilesIn(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".ttf" && ext != ".otf" {
			continue
		}
		files = append(files, filepath.Join(dir, entry.Name()))
	}
	sort.Strings(files)
	return files
}
