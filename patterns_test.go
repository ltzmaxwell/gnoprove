package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestNoNewTextPatterns: a promise is read by promise.go, as syntax; a pattern
// over its text misses `(*x).f` and `x . f` (FP-193). oracle/PATTERNS holds how
// many patterns each file still has, and a count may only go down.
func TestNoNewTextPatterns(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	made := regexp.MustCompile(`regexp\.MustCompile\(|\breWord\(|\bidentWord\.`)
	var got []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(made.FindAll(src, -1)); n > 0 {
			got = append(got, fmt.Sprintf("%s %d", f, n))
		}
	}
	const list = "oracle/PATTERNS"
	head := "# Text patterns (regexp, reWord, identWord) in each file of gnoprove. They read\n" +
		"# Viper this tool wrote, or messages; a promise is read by promise.go instead.\n" +
		"# After removing one: go test -run TestNoNewTextPatterns . -update\n"
	if *update {
		if err := os.WriteFile(list, []byte(head+strings.Join(got, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSpace(strings.TrimPrefix(string(b), head)), "\n")
	for _, g := range got {
		if !slices.Contains(want, g) {
			t.Errorf("%s patterns, which %s does not say: read a promise with promise.go", g, list)
		}
	}
}
