// internal/storage/naming.go
package storage

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// unsafeChars matches anything we don't want in a filesystem name.
// We allow letters/digits/space/dash/underscore/dot; everything else becomes "_".
var unsafeChars = regexp.MustCompile(`[^a-zA-Z0-9 ._-]+`)

// BuildRelPath produces a deterministic, filesystem-safe relative path scoped
// to the given file kind:
//
//	<root>/<artist>/<album>/<title>.<ext>   if artist != "" && album != ""
//	<root>/<album>/<title>.<ext>            else if album != ""
//	<root>/<artist>/<title>.<ext>           else if artist != ""
//	<root>/<title>.<ext>                    else
//
// <root> is "music" for kind=="audio", "artwork" for kind=="artwork", and
// "lyrics" for kind=="lyrics". All path components are sanitized and
// length-capped; the extension must be allowed for the given kind.
func BuildRelPath(kind, album, artist, title, ext string) (string, error) {
	root, err := rootFor(kind)
	if err != nil {
		return "", err
	}

	titleClean := sanitizeName(title)
	if titleClean == "" {
		return "", errors.New("title required to build path")
	}

	ext = strings.ToLower(ext)
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	if extAllowed := allowedExt[kind]; !extAllowed[ext] {
		return "", fmt.Errorf("unsupported %s extension %q", kind, ext)
	}

	file := titleClean + ext

	albumClean := sanitizeName(album)
	artistClean := sanitizeName(artist)

	// Build the directory chain, skipping empty components.
	var dir string
	switch {
	case artistClean != "" && albumClean != "":
		dir = filepath.Join(artistClean, albumClean)
	case albumClean != "":
		dir = albumClean
	case artistClean != "":
		dir = artistClean
	default:
		dir = ""
	}

	if dir == "" {
		return filepath.ToSlash(filepath.Join(root, file)), nil
	}
	return filepath.ToSlash(filepath.Join(root, dir, file)), nil
}

// sanitizeName makes a single path component safe: no slashes, no dots-that-escape,
// no control chars, capped at 120 bytes so "<dirname>/<filename>" stays < 255.
func sanitizeName(s string) string {
	s = strings.TrimSpace(s)
	// Replace path separators and any Windows-reserved chars.
	s = strings.NewReplacer(
		"/", "_", `\`, "_",
		":", "_", "*", "_",
		"?", "_", `"`, "_",
		"<", "_", ">", "_",
		"|", "_", "\x00", "_",
	).Replace(s)
	// Collapse anything else unsafe.
	s = unsafeChars.ReplaceAllString(s, "_")
	// Kill leading/trailing dots and spaces (Windows hates trailing dot/space).
	s = strings.Trim(s, " .")
	// Collapse repeated separators.
	for strings.Contains(s, "__") {
		s = strings.ReplaceAll(s, "__", "_")
	}
	// Cap length. Keep the first 120 bytes; safe for most filesystems.
	if len(s) > 120 {
		s = strings.ToValidUTF8(s[:120], "")
		s = strings.TrimRight(s, " .")
	}
	// Reject reserved names on Windows-like FSes (NUL, CON, PRN, AUX, COM1, ...).
	if isReservedName(s) {
		s = "_" + s
	}
	// Unicode normalization: strip combining marks etc. Optional but nice.
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return s
}

func isReservedName(s string) bool {
	switch strings.ToUpper(s) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	}
	return false
}
