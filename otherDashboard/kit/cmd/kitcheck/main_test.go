package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFiles lays out a small kit and tool in a temporary folder.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func oneTool() map[string]toolInfo {
	return map[string]toolInfo{"infra-node": {Dir: "tool", Module: "infra-node"}}
}

func statuses(rs []result) string {
	var s []string
	for _, r := range rs {
		s = append(s, r.target+"="+r.status)
	}
	return strings.Join(s, " ")
}

func TestFindRegionsInEveryCommentStyle(t *testing.T) {
	lines := strings.Split("own\n// kit:begin api\nA\nB\n// kit:end api\n/* kit:begin tokens */\n/* kit:end tokens */\n<!-- kit:begin head -->\nH\n<!-- kit:end head -->", "\n")
	rs, err := findRegions(lines)
	if err != nil {
		t.Fatal(err)
	}
	if got := rs["api"].content(lines); got != "A\nB" {
		t.Errorf("api = %q", got)
	}
	if got := rs["tokens"].content(lines); got != "" {
		t.Errorf("tokens = %q, want empty", got)
	}
	if got := rs["head"].content(lines); got != "H" {
		t.Errorf("head = %q", got)
	}
}

// A broken marker must stop the check: a sync would otherwise replace the
// wrong lines of a tool's file.
func TestFindRegionsRefusesBrokenMarkers(t *testing.T) {
	for name, text := range map[string]string{
		"never closed": "// kit:begin a\nx",
		"nested":       "// kit:begin a\n// kit:begin b\n// kit:end b\n// kit:end a",
		"wrong end":    "// kit:begin a\n// kit:end b",
		"end only":     "// kit:end a",
		"twice":        "// kit:begin a\n// kit:end a\n// kit:begin a\n// kit:end a",
	} {
		if _, err := findRegions(strings.Split(text, "\n")); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// The heart of the tool: a sync replaces only the lines between the markers,
// keeps the tool's own code and its Windows line endings, and a second check
// then says ok.
func TestRegionSyncKeepsOwnCodeAndLineEndings(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"kit.js":      "// kit:begin api\nfunction api() { return 2; }\n// kit:end api\n",
		"tool/app.js": "own1\r\n// kit:begin api\r\nfunction api() { return 1; }\r\n// kit:end api\r\nown2\r\n",
	})
	m := manifest{Tools: oneTool(), Regions: []regionItem{{Kit: "kit.js", To: "app.js", Names: []string{"api"}}}}

	rs, err := run(m, dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := statuses(rs); got != "app.js #api=DRIFT" {
		t.Fatalf("report = %s", got)
	}
	if rs[0].detail == "" {
		t.Error("a drift says nothing about where")
	}

	if rs, err = run(m, dir, true); err != nil || statuses(rs) != "app.js #api=synced" {
		t.Fatalf("sync = %s, %v", statuses(rs), err)
	}
	want := "own1\r\n// kit:begin api\r\nfunction api() { return 2; }\r\n// kit:end api\r\nown2\r\n"
	if got := read(t, filepath.Join(dir, "tool/app.js")); got != want {
		t.Errorf("after sync:\n%q\nwant\n%q", got, want)
	}

	if rs, err = run(m, dir, false); err != nil || statuses(rs) != "app.js #api=ok" {
		t.Errorf("after sync the check says %s, %v", statuses(rs), err)
	}
}

// Two regions in one file, where the first one grows: the second must still
// be replaced at its new place.
func TestSyncOfTwoRegionsWhenTheFirstGrows(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"kit.js":      "// kit:begin a\n1\n2\n3\n// kit:end a\n// kit:begin b\nB\n// kit:end b\n",
		"tool/app.js": "// kit:begin a\n1\n// kit:end a\nmine\n// kit:begin b\nold\n// kit:end b\n",
	})
	m := manifest{Tools: oneTool(), Regions: []regionItem{{Kit: "kit.js", To: "app.js", Names: []string{"a", "b"}}}}
	if _, err := run(m, dir, true); err != nil {
		t.Fatal(err)
	}
	want := "// kit:begin a\n1\n2\n3\n// kit:end a\nmine\n// kit:begin b\nB\n// kit:end b\n"
	if got := read(t, filepath.Join(dir, "tool/app.js")); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

// Where a region goes in a tool's file is the tool's choice: kitcheck reports
// missing markers and leaves the file alone, even with -sync.
func TestMissingMarkersAreReportedNotInvented(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"kit.js":      "// kit:begin api\nx\n// kit:end api\n",
		"tool/app.js": "only my own code\n",
	})
	m := manifest{Tools: oneTool(), Regions: []regionItem{{Kit: "kit.js", To: "app.js", Names: []string{"api"}}}}
	rs, err := run(m, dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := statuses(rs); got != "app.js #api=MISSING" {
		t.Errorf("report = %s", got)
	}
	if got := read(t, filepath.Join(dir, "tool/app.js")); got != "only my own code\n" {
		t.Errorf("the file was changed: %q", got)
	}
	if report(&bytes.Buffer{}, rs) != 1 {
		t.Error("a missing region is not counted as something to fix")
	}
}

func TestGoFileGetsTheToolsModule(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"_shared/go/auth.go": "package web\n\nimport \"kitmodule/internal/store\"\n",
	})
	m := manifest{Tools: oneTool(), Files: []fileItem{{Kit: "_shared/go/auth.go", To: "internal/web/auth.go"}}}

	rs, err := run(m, dir, false)
	if err != nil || statuses(rs) != "internal/web/auth.go=MISSING" {
		t.Fatalf("before = %s, %v", statuses(rs), err)
	}
	if _, err := run(m, dir, true); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, "tool/internal/web/auth.go")); !strings.Contains(got, `"infra-node/internal/store"`) {
		t.Errorf("the import was not filled in: %q", got)
	}
	if rs, err = run(m, dir, false); err != nil || statuses(rs) != "internal/web/auth.go=ok" {
		t.Errorf("after = %s, %v", statuses(rs), err)
	}
}

// A picture is compared byte for byte: a \r\n inside it is data, not a line
// ending.
func TestBinaryFileIsComparedByteForByte(t *testing.T) {
	pic := "\x89PNG\r\n\x1a\n\x00\x01"
	dir := writeFiles(t, map[string]string{
		"_shared/web/a.jpg": pic,
		"tool/web/a.jpg":    "\x89PNG\n\x1a\n\x00\x01",
	})
	m := manifest{Tools: oneTool(), Files: []fileItem{{Kit: "_shared/web/a.jpg", To: "web/a.jpg"}}}
	if rs, _ := run(m, dir, false); statuses(rs) != "web/a.jpg=DRIFT" {
		t.Fatalf("report = %s", statuses(rs))
	}
	if _, err := run(m, dir, true); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, "tool/web/a.jpg")); got != pic {
		t.Errorf("after sync %q, want %q", got, pic)
	}
}

func TestLoadManifestRefusesMistakes(t *testing.T) {
	for name, text := range map[string]string{
		"unknown field": `{"tools": {"a": {"dir": "x", "module": "a"}}, "file": []}`,
		"unknown tool":  `{"tools": {"a": {"dir": "x", "module": "a"}}, "files": [{"kit": "k", "to": "t", "tools": ["b"]}]}`,
		"no tools":      `{"tools": {}}`,
		"no module":     `{"tools": {"a": {"dir": "x"}}}`,
		"region names":  `{"tools": {"a": {"dir": "x", "module": "a"}}, "regions": [{"kit": "k", "to": "t"}]}`,
	} {
		dir := writeFiles(t, map[string]string{"kit.json": text})
		if _, err := loadManifest(filepath.Join(dir, "kit.json")); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// The real manifest must stay readable; this does not look at the tools.
func TestTheRealManifestLoads(t *testing.T) {
	m, err := loadManifest(filepath.Join("..", "..", "kit.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Tools) != 3 {
		t.Errorf("%d tools, want 3", len(m.Tools))
	}
	for _, f := range m.Files {
		if _, err := os.Stat(filepath.Join("..", "..", f.Kit)); err != nil {
			t.Errorf("the kit file %s is not there", f.Kit)
		}
	}
	// Every region the manifest names must be in the kit, with sound markers.
	for _, item := range m.Regions {
		data, err := os.ReadFile(filepath.Join("..", "..", item.Kit))
		if err != nil {
			t.Fatal(err)
		}
		regions, err := findRegions(strings.Split(normalize(data), "\n"))
		if err != nil {
			t.Fatalf("%s: %v", item.Kit, err)
		}
		for _, n := range item.Names {
			if _, ok := regions[n]; !ok {
				t.Errorf("%s has no region %s", item.Kit, n)
			}
		}
	}
}

func TestCSSTokensSplitsLightAndDark(t *testing.T) {
	css := `/* --not: a token; */
:root {
  --bg: #fff;
  --font: Inter,  sans-serif; /* spaces are folded */
}
.x { --local: 1px; }
@media (prefers-color-scheme: dark) {
  :root {
    --bg: #000;
  }
}`
	got := cssTokens(css)
	want := map[string]string{"light --bg": "#fff", "light --font": "Inter, sans-serif", "dark --bg": "#000"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func TestCompareTokens(t *testing.T) {
	kit := map[string]string{"light --bg": "#fff", "light --warn": "#d97917", "dark --bg": "#000"}
	headnode := map[string]string{"light --bg": "#fff", "dark --bg": "#111", "light --new": "1px"}
	got := strings.Join(compareTokens(kit, headnode), "\n")
	want := "dark --bg: kit \"#000\", headnode \"#111\"\nlight --new: only in headnode\nlight --warn: only in the kit"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// headnode is read only, and its absence is a note, not a failure.
func TestHeadnodeNotes(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"kit.css":  "/* kit:begin tokens */\n:root {\n  --bg: #fff;\n  --warn: #d97917;\n}\n/* kit:end tokens */\n",
		"head.css": ":root { --bg: #fff; }\n",
	})
	m := manifest{Headnode: &headnodeCheck{CSS: "head.css", Kit: "kit.css", Region: "tokens"}}
	notes, err := headnodeNotes(m, dir)
	if err != nil || strings.Join(notes, "|") != "light --warn: only in the kit" {
		t.Errorf("notes = %q, %v", notes, err)
	}
	if read(t, filepath.Join(dir, "head.css")) != ":root { --bg: #fff; }\n" {
		t.Error("headnode's file was changed")
	}

	m.Headnode.CSS = "gone.css"
	notes, err = headnodeNotes(m, dir)
	if err != nil || len(notes) != 1 || !strings.Contains(notes[0], "not there") {
		t.Errorf("missing file: %q, %v", notes, err)
	}
}
