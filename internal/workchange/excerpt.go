package workchange

import (
	"bytes"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func (r Revision) fileHash() string {
	if r.FileSHA256 != "" {
		return r.FileSHA256
	}
	return r.SHA256
}

// VerifiedTextWindow keeps a bounded preview of the exact changed lines for
// large live text files. The captured bytes and full file have distinct hashes.
func VerifiedTextWindow(path string, before, after []byte) (Change, bool) {
	if change, ok := Verified(path, before, after); ok {
		return change, true
	}
	if Limit(path) != maxText || office[strings.ToLower(filepath.Ext(path))] ||
		len(path) > 4096 || before == nil || after == nil || bytes.Equal(before, after) ||
		!utf8.Valid(before) || !utf8.Valid(after) || bytes.IndexByte(before, 0) >= 0 || bytes.IndexByte(after, 0) >= 0 {
		return Change{}, false
	}
	oldLines, newLines := bytes.SplitAfter(before, []byte("\n")), bytes.SplitAfter(after, []byte("\n"))
	common := 0
	for common < min(len(oldLines), len(newLines)) && bytes.Equal(oldLines[common], newLines[common]) {
		common++
	}
	line := max(0, common-2)
	window := func(full []byte, lines [][]byte) *Revision {
		data := bytes.Join(lines[line:min(len(lines), common+8)], nil)
		limit := min(len(data), 4096)
		if limit < len(data) {
			for !utf8.RuneStart(data[limit]) {
				limit--
			}
		}
		data = data[:limit]
		return &Revision{SHA256: digest(data), FileSHA256: digest(full), Data: data}
	}
	return Change{Path: path, Line: line + 1, Before: window(before, oldLines), After: window(after, newLines)}, true
}
