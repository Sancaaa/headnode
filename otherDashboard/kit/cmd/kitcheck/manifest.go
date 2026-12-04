package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// manifest is kit.json: which tools there are, and what the kit shares with them.
type manifest struct {
	Tools   map[string]toolInfo `json:"tools"`
	Files   []fileItem          `json:"files"`
	Regions []regionItem        `json:"regions"`

	// Headnode is optional: where to read headnode's tokens from (tokens.go).
	Headnode *headnodeCheck `json:"headnode"`
}

// toolInfo says where a tool is (relative to kit.json) and its Go module path,
// which replaces kitmodule/ in the kit's Go imports.
type toolInfo struct {
	Dir    string `json:"dir"`
	Module string `json:"module"`
}

// fileItem is a whole file: the kit's copy, and where it goes in each tool.
// An empty Tools list means every tool.
type fileItem struct {
	Kit   string   `json:"kit"`
	To    string   `json:"to"`
	Tools []string `json:"tools"`
}

// regionItem is a set of marked regions inside a file that also holds the
// tool's own code (app.js, style.css).
type regionItem struct {
	Kit   string   `json:"kit"`
	To    string   `json:"to"`
	Names []string `json:"names"`
	Tools []string `json:"tools"`
}

// loadManifest reads kit.json strictly: an unknown field or tool is a typo
// that would otherwise silently check nothing.
func loadManifest(path string) (manifest, error) {
	var m manifest
	data, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}
	if len(m.Tools) == 0 {
		return m, fmt.Errorf("%s: no tools", path)
	}
	for name, t := range m.Tools {
		if t.Dir == "" || t.Module == "" {
			return m, fmt.Errorf("%s: tool %q needs dir and module", path, name)
		}
	}
	check := func(what string, tools []string) error {
		for _, name := range tools {
			if _, ok := m.Tools[name]; !ok {
				return fmt.Errorf("%s: %s names unknown tool %q", path, what, name)
			}
		}
		return nil
	}
	for _, f := range m.Files {
		if f.Kit == "" || f.To == "" {
			return m, fmt.Errorf("%s: a file needs kit and to", path)
		}
		if err := check(f.Kit, f.Tools); err != nil {
			return m, err
		}
	}
	for _, r := range m.Regions {
		if r.Kit == "" || r.To == "" || len(r.Names) == 0 {
			return m, fmt.Errorf("%s: a region item needs kit, to and names", path)
		}
		if err := check(r.Kit, r.Tools); err != nil {
			return m, err
		}
	}
	if h := m.Headnode; h != nil && (h.CSS == "" || h.Kit == "" || h.Region == "") {
		return m, fmt.Errorf("%s: headnode needs css, kit and region", path)
	}
	return m, nil
}

// toolsFor turns an item's tool list into the tools it applies to, in a fixed
// order so the report reads the same every run.
func (m manifest) toolsFor(listed []string) []string {
	names := listed
	if len(names) == 0 {
		for name := range m.Tools {
			names = append(names, name)
		}
	}
	names = append([]string(nil), names...)
	sort.Strings(names)
	return names
}
