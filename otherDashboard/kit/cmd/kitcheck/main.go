// Command kitcheck keeps the shared code of the dashboards in step with
// otherDashboard/kit (OD-36, plans/06-kit.md).
//
// The kit holds one reference copy of what infra-node, factory-node and
// orchestra-node share. kit.json lists it: whole files, and named regions
// inside files that also hold a tool's own code. Without flags kitcheck only
// reports; with -sync it copies the kit into the tools. It never touches a
// tool's own code and never invents a region's markers. headnode it only
// reads: its tokens are compared with the kit's, as information (tokens.go).
//
// Run it in otherDashboard/kit:
//
//	go run ./cmd/kitcheck          report, exit 1 when something is off
//	go run ./cmd/kitcheck -sync    copy the kit in, then report
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	statusOK      = "ok"
	statusDrift   = "DRIFT"
	statusMissing = "MISSING"
	statusSynced  = "synced"
)

// result is one line of the report: one item in one tool.
type result struct {
	tool, target, status, detail string
}

func main() {
	manifestPath := flag.String("manifest", "kit.json", "the manifest; the paths in it are relative to its folder")
	sync := flag.Bool("sync", false, "copy the kit into the tools where they differ")
	flag.Parse()

	m, err := loadManifest(*manifestPath)
	if err != nil {
		fail(err)
	}
	results, err := run(m, filepath.Dir(*manifestPath), *sync)
	if err != nil {
		fail(err)
	}
	bad := report(os.Stdout, results)
	notes, err := headnodeNotes(m, filepath.Dir(*manifestPath))
	if err != nil {
		fail(err)
	}
	printNotes(os.Stdout, notes)
	if bad > 0 {
		os.Exit(1)
	}
}

// printNotes shows the headnode comparison. It never changes the exit code:
// the tools follow the kit, and the kit follows headnode by a person's choice.
func printNotes(w io.Writer, notes []string) {
	if len(notes) == 0 {
		return
	}
	fmt.Fprintln(w, "\nheadnode tokens (information, not drift):")
	for _, n := range notes {
		fmt.Fprintln(w, "  "+n)
	}
}

// fail is for a broken kit or manifest, not for drift: exit 2, so a script
// can tell "the tools differ" (1) from "the check itself could not run" (2).
func fail(err error) {
	fmt.Fprintln(os.Stderr, "kitcheck:", err)
	os.Exit(2)
}

// run checks (and with sync, fixes) every item of the manifest in every tool
// it applies to.
func run(m manifest, base string, sync bool) ([]result, error) {
	var out []result
	for _, f := range m.Files {
		kit, err := os.ReadFile(filepath.Join(base, f.Kit))
		if err != nil {
			return nil, err
		}
		for _, name := range m.toolsFor(f.Tools) {
			t := m.Tools[name]
			r, err := checkFile(kit, isText(f.Kit), filepath.Join(base, t.Dir, f.To), t.Module, sync)
			if err != nil {
				return nil, err
			}
			r.tool, r.target = name, f.To
			out = append(out, r)
		}
	}
	for _, item := range m.Regions {
		data, err := os.ReadFile(filepath.Join(base, item.Kit))
		if err != nil {
			return nil, err
		}
		kitLines := strings.Split(normalize(data), "\n")
		kitRegions, err := findRegions(kitLines)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", item.Kit, err)
		}
		for _, n := range item.Names {
			if _, ok := kitRegions[n]; !ok {
				return nil, fmt.Errorf("%s: the kit has no region %s", item.Kit, n)
			}
		}
		for _, name := range m.toolsFor(item.Tools) {
			t := m.Tools[name]
			rs, err := checkRegions(kitLines, kitRegions, item.Names, filepath.Join(base, t.Dir, item.To), t.Module, sync)
			if err != nil {
				return nil, err
			}
			for i := range rs {
				rs[i].tool = name
				rs[i].target = item.To + " #" + rs[i].target
			}
			out = append(out, rs...)
		}
	}
	return out, nil
}

// checkFile compares a whole file. Text is compared without line endings and
// with the tool's module filled in; anything else byte for byte.
func checkFile(kit []byte, text bool, path, module string, sync bool) (result, error) {
	got, err := os.ReadFile(path)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return result{}, err
	}

	want := kit
	detail := "the bytes differ"
	if text {
		wantText := forTool(normalize(kit), module)
		if !missing && wantText == normalize(got) {
			return result{status: statusOK}, nil
		}
		crlf := !missing && bytes.Contains(got, []byte("\r\n"))
		want = []byte(withLineEndings(wantText, crlf))
		detail = firstDifference(wantText, normalize(got))
	} else if !missing && bytes.Equal(kit, got) {
		return result{status: statusOK}, nil
	}

	if !sync {
		if missing {
			return result{status: statusMissing, detail: "the file is not there"}, nil
		}
		return result{status: statusDrift, detail: detail}, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return result{}, err
	}
	if err := os.WriteFile(path, want, 0o644); err != nil {
		return result{}, err
	}
	return result{status: statusSynced}, nil
}

// checkRegions compares the named regions of one tool file with the kit's.
// The file is written once, after every region is handled, and only when
// something changed.
func checkRegions(kitLines []string, kitRegions map[string]region, names []string, path, module string, sync bool) ([]result, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		var out []result
		for _, n := range names {
			out = append(out, result{target: n, status: statusMissing, detail: "the file is not there"})
		}
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	crlf := bytes.Contains(data, []byte("\r\n"))
	lines := strings.Split(normalize(data), "\n")
	have, err := findRegions(lines)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	var out []result
	changed := false
	for _, n := range names {
		want := forTool(kitRegions[n].content(kitLines), module)
		r, ok := have[n]
		switch {
		case !ok:
			// A region's place in a tool's file is a choice of that tool, so
			// kitcheck does not guess it.
			out = append(out, result{target: n, status: statusMissing,
				detail: "no kit:begin " + n + " / kit:end " + n + " markers: add them where this code belongs"})
		case r.content(lines) == want:
			out = append(out, result{target: n, status: statusOK})
		case !sync:
			out = append(out, result{target: n, status: statusDrift, detail: firstDifference(want, r.content(lines))})
		default:
			lines = replaceRegion(lines, r, want)
			changed = true
			out = append(out, result{target: n, status: statusSynced})
			// The lines after this region moved, so the other regions are
			// found again before the next one is replaced.
			if have, err = findRegions(lines); err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
		}
	}
	if changed {
		text := withLineEndings(strings.Join(lines, "\n"), crlf)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// report prints one line per item and a total, and returns how many need
// fixing (drift or missing).
func report(w io.Writer, results []result) int {
	bad := 0
	for _, r := range results {
		line := fmt.Sprintf("%-16s %-44s %s", r.tool, r.target, r.status)
		if r.detail != "" {
			line += "  " + r.detail
		}
		fmt.Fprintln(w, line)
		if r.status == statusDrift || r.status == statusMissing {
			bad++
		}
	}
	fmt.Fprintf(w, "\n%d checked, %d to fix\n", len(results), bad)
	return bad
}
