package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTypeBoundSuperset: on every -realms fixture and corpus excerpt, every
// own object the flow exposes has a type the type bound reaches.
func TestTypeBoundSuperset(t *testing.T) {
	var runs [][2]string
	dirs, _ := os.ReadDir("testdata/realms")
	for _, d := range dirs {
		fs, _ := filepath.Glob(filepath.Join("testdata/realms", d.Name(), "*.gno"))
		for _, f := range fs {
			runs = append(runs, [2]string{filepath.Join("testdata/realms", d.Name()), f})
		}
	}
	for _, p := range corpusExcerpts() {
		runs = append(runs, [2]string{"", p})
	}
	checked := 0
	for _, r := range runs {
		if r[0] != "" {
			if _, err := loadRealms(r[0]); err != nil {
				continue
			}
		} else {
			realmFiles, realmFileSet = map[string]string{}, map[string]bool{}
		}
		_, tr, err := translatePackage([]string{r[1]}, false)
		if err != nil || tr.pt == nil || tr.tb == nil {
			continue
		}
		checked++
		for o := range tr.pt.exposed {
			typ := tr.pt.objs[o].typ
			if o == extObj || typ == nil {
				continue // ext, and the walker's own pointer and slice cells, have no declared type
			}
			if _, ok := tr.tb.covers(typ); !ok {
				t.Errorf("%s: %s (type %s) is exposed by the flow, not by the type bound", r[1], o, typeKey(typ))
			}
		}
	}
	if checked < 50 {
		t.Errorf("only %d files checked", checked)
	}
}
