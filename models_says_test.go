package main

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// Every shipped predicate without a body has a line in modelSays: a caller owes
// what it says, and only that line prints it.
func TestModelSaysIsComplete(t *testing.T) {
	bare := regexp.MustCompile(`(?m)^predicate\s+([A-Za-z_]\w*)\([^)]*\)[ \t]*$`)
	found := map[string]bool{}
	err := fs.WalkDir(shippedSpecs, "speclib", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".spec") {
			return err
		}
		src, err := fs.ReadFile(shippedSpecs, path)
		if err != nil {
			return err
		}
		module := strings.TrimSuffix(strings.TrimPrefix(path, "speclib/"), ".spec")
		text := string(src)
		for _, m := range bare.FindAllStringSubmatchIndex(text, -1) {
			if strings.HasPrefix(strings.TrimSpace(text[m[1]:]), "{") {
				continue
			}
			found[module+" "+text[m[2]:m[3]]] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) < 10 {
		t.Fatalf("only %d predicates without a body found", len(found))
	}
	for key := range found {
		if _, ok := modelSays[key]; !ok {
			t.Errorf("modelSays has no line for %s", key)
		}
	}
	for key := range modelSays {
		if !found[key] {
			t.Errorf("modelSays names %s, which the library does not have", key)
		}
	}
}
