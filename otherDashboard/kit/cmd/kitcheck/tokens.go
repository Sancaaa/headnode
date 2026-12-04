package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// headnodeCheck says where headnode's stylesheet is and which kit region holds
// the tokens. The kit's look follows headnode (OD-36), so kitcheck reads
// headnode's tokens and says where the kit's part from them. It only reads:
// headnode is never changed from here, and what it finds is information, not
// drift, because the kit may need a token headnode does not (--warn).
type headnodeCheck struct {
	CSS    string `json:"css"`
	Kit    string `json:"kit"`
	Region string `json:"region"`
}

var (
	commentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)
	rootRe    = regexp.MustCompile(`:root\s*\{([^{}]*)\}`)
	tokenRe   = regexp.MustCompile(`(--[A-Za-z0-9-]+)\s*:\s*([^;]+);`)
	darkRe    = regexp.MustCompile(`@media\s*\(\s*prefers-color-scheme\s*:\s*dark\s*\)\s*\{`)
)

// cssTokens reads the custom properties of the :root blocks, keyed as
// "light --name" or "dark --name" by whether the block sits inside the dark
// color-scheme query.
func cssTokens(text string) map[string]string {
	text = commentRe.ReplaceAllString(text, "")
	var dark [][2]int
	for _, loc := range darkRe.FindAllStringIndex(text, -1) {
		depth := 1
		end := loc[1]
		for end < len(text) && depth > 0 {
			switch text[end] {
			case '{':
				depth++
			case '}':
				depth--
			}
			end++
		}
		dark = append(dark, [2]int{loc[0], end})
	}
	out := map[string]string{}
	for _, block := range rootRe.FindAllStringSubmatchIndex(text, -1) {
		scheme := "light"
		for _, d := range dark {
			if block[0] >= d[0] && block[1] <= d[1] {
				scheme = "dark"
			}
		}
		for _, t := range tokenRe.FindAllStringSubmatch(text[block[2]:block[3]], -1) {
			out[scheme+" "+t[1]] = strings.Join(strings.Fields(t[2]), " ")
		}
	}
	return out
}

// compareTokens lists where the kit's tokens and headnode's part, one line each,
// sorted so the output reads the same every run.
func compareTokens(kit, headnode map[string]string) []string {
	var notes []string
	for key, value := range kit {
		other, ok := headnode[key]
		switch {
		case !ok:
			notes = append(notes, key+": only in the kit")
		case other != value:
			notes = append(notes, fmt.Sprintf("%s: kit %q, headnode %q", key, value, other))
		}
	}
	for key := range headnode {
		if _, ok := kit[key]; !ok {
			notes = append(notes, key+": only in headnode")
		}
	}
	sort.Strings(notes)
	return notes
}

// headnodeNotes runs the check the manifest asks for. A missing headnode file
// is a note too: the kit still works without it.
func headnodeNotes(m manifest, base string) ([]string, error) {
	if m.Headnode == nil {
		return nil, nil
	}
	hc := m.Headnode
	data, err := os.ReadFile(filepath.Join(base, hc.CSS))
	if errors.Is(err, fs.ErrNotExist) {
		return []string{hc.CSS + " is not there: not compared"}, nil
	}
	if err != nil {
		return nil, err
	}
	kitData, err := os.ReadFile(filepath.Join(base, hc.Kit))
	if err != nil {
		return nil, err
	}
	lines := strings.Split(normalize(kitData), "\n")
	regions, err := findRegions(lines)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", hc.Kit, err)
	}
	r, ok := regions[hc.Region]
	if !ok {
		return nil, fmt.Errorf("%s: the kit has no region %s", hc.Kit, hc.Region)
	}
	return compareTokens(cssTokens(r.content(lines)), cssTokens(normalize(data))), nil
}
