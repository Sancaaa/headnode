package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// modulePlaceholder is how the kit's Go files write their own module in
// imports: "kitmodule/internal/store" becomes "infra-node/internal/store".
const modulePlaceholder = "kitmodule"

// textExt are the files compared as text: line endings are ignored, and the
// module placeholder is filled in. Anything else (a picture) is compared byte
// for byte.
var textExt = map[string]bool{
	".go": true, ".js": true, ".css": true, ".html": true, ".svg": true,
	".md": true, ".json": true, ".sh": true, ".sql": true,
}

func isText(path string) bool {
	return textExt[strings.ToLower(filepath.Ext(path))]
}

// normalize drops Windows line endings so a file edited on Windows and the
// same file edited on Linux compare equal.
func normalize(b []byte) string {
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// forTool fills in the tool's module path.
func forTool(kitText, module string) string {
	return strings.ReplaceAll(kitText, modulePlaceholder+"/", module+"/")
}

// withLineEndings puts back the line endings the tool's file used, so a sync
// never turns a whole file into a diff.
func withLineEndings(text string, crlf bool) string {
	if crlf {
		return strings.ReplaceAll(text, "\n", "\r\n")
	}
	return text
}

// A marker line holds "kit:begin NAME" or "kit:end NAME", in whatever comment
// the language uses: // kit:begin api, /* kit:begin tokens */, <!-- ... -->.
var markerRe = regexp.MustCompile(`kit:(begin|end) ([A-Za-z0-9_.-]+)`)

// region is where a named region sits: the line numbers (0-based) of its
// begin and end markers. Its content is the lines strictly between them.
type region struct {
	begin, end int
}

// findRegions finds every marked region in a text. Markers must pair up and
// must not nest: a broken marker would make a sync replace the wrong lines.
func findRegions(lines []string) (map[string]region, error) {
	found := map[string]region{}
	open := ""
	openAt := 0
	for i, line := range lines {
		m := markerRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		kind, name := m[1], m[2]
		switch {
		case kind == "begin" && open != "":
			return nil, fmt.Errorf("line %d: kit:begin %s inside %s, which is not closed", i+1, name, open)
		case kind == "begin":
			if _, dup := found[name]; dup {
				return nil, fmt.Errorf("line %d: region %s is marked twice", i+1, name)
			}
			open, openAt = name, i
		case kind == "end" && name != open:
			return nil, fmt.Errorf("line %d: kit:end %s does not close %q", i+1, name, open)
		default:
			found[name] = region{begin: openAt, end: i}
			open = ""
		}
	}
	if open != "" {
		return nil, fmt.Errorf("line %d: kit:begin %s is never closed", openAt+1, open)
	}
	return found, nil
}

// content is the text between a region's markers.
func (r region) content(lines []string) string {
	return strings.Join(lines[r.begin+1:r.end], "\n")
}

// replaceRegion puts new content between a region's markers, and leaves every
// other line, the markers included, as it was.
func replaceRegion(lines []string, r region, content string) []string {
	out := append([]string(nil), lines[:r.begin+1]...)
	if content != "" {
		out = append(out, strings.Split(content, "\n")...)
	}
	return append(out, lines[r.end:]...)
}

// firstDifference says where two texts part, so the report points at a line
// instead of only saying "different".
func firstDifference(want, got string) string {
	w := strings.Split(want, "\n")
	g := strings.Split(got, "\n")
	for i := 0; i < len(w) || i < len(g); i++ {
		var wl, gl string
		if i < len(w) {
			wl = w[i]
		}
		if i < len(g) {
			gl = g[i]
		}
		if wl != gl || i >= len(w) || i >= len(g) {
			return fmt.Sprintf("line %d: kit %q, tool %q", i+1, clip(wl), clip(gl))
		}
	}
	return "same text"
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 60 {
		return s[:60] + "…"
	}
	return s
}
