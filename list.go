package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/cempack/epi/internal/workspace"
)

// listProject is one project in `epi list --json`, for other tools (work
// mode in epitech-toolkit picks the project and subject to open from it).
type listProject struct {
	Name             string        `json:"name"`
	Path             string        `json:"path"`
	Module           string        `json:"module"`
	Tek              string        `json:"tek"`
	Subjects         []listSubject `json:"subjects"`
	Bootstrap        string        `json:"bootstrap,omitempty"`
	InBootstrapPhase bool          `json:"in_bootstrap_phase"`
	HasMain          bool          `json:"has_main"`
	LastActivity     time.Time     `json:"last_activity"`
	Dirty            int           `json:"dirty"`
	Ahead            int           `json:"ahead"`
}

type listSubject struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

// validUTF8 reports whether every string is valid UTF-8. JSON encoding would
// silently replace invalid bytes with U+FFFD, producing a wrong path.
func validUTF8(ss ...string) bool {
	for _, s := range ss {
		if !utf8.ValidString(s) {
			return false
		}
	}
	return true
}

// warnSkipped tells the user on stderr that a path was left out of the JSON.
func warnSkipped(path string) {
	fmt.Fprintf(os.Stderr, "epi: skipping %s: name is not valid UTF-8\n", strconv.Quote(path))
}

// writeList prints every project, most recently active first.
func writeList(w io.Writer, root string) error {
	mods, err := workspace.Scan(root)
	if err != nil {
		return err
	}
	out := []listProject{}
	for _, m := range mods {
		for _, p := range m.Projects {
			if !validUTF8(p.Path, p.Name) {
				warnSkipped(p.Path)
				continue
			}
			item := listProject{
				Name: p.Name, Path: p.Path, Module: m.Dir, Tek: m.Tek,
				Subjects: []listSubject{}, InBootstrapPhase: p.InBootstrapPhase(), HasMain: p.HasMain,
				LastActivity: p.LatestActivity(), Dirty: p.Git.Dirty + p.Git.Untracked, Ahead: p.Git.Ahead,
			}
			if p.Bootstrap.HasDir {
				item.Bootstrap = p.Bootstrap.Dir
			}
			for _, s := range p.Subjects {
				if !validUTF8(s.Path, s.Name) {
					warnSkipped(s.Path)
					continue
				}
				item.Subjects = append(item.Subjects, listSubject{Name: s.Name, Path: s.Path, Kind: s.Kind, Label: s.Label})
			}
			out = append(out, item)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].LastActivity.After(out[j].LastActivity) })
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
