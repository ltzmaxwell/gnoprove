package main

import (
	"go/types"
	"os"
	"path/filepath"
	"testing"
)

// A built-in function name has go/types' invalid type, but no value can have
// it, so it must not join the interface reach union (T324).
func TestBuiltinNotCandidate(t *testing.T) {
	src := []byte(`package p

type S struct{ n int }

func F(s *S) int {
	println(len("ab"))
	return s.n
}
`)
	dir := t.TempDir()
	path := filepath.Join(dir, "b.gno")
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}
	idx := checkTypes(path, src)
	if idx == nil || !idx.ok {
		t.Fatal("the built-in source did not type-check")
	}
	if len(idx.candidates) == 0 {
		t.Fatal("no candidates recorded, so the check would be vacuous")
	}
	for _, typ := range idx.candidates {
		if types.Identical(typ, types.Typ[types.Invalid]) {
			t.Fatalf("a built-in name became a candidate type: %s", describeIndexed(typ))
		}
	}
}
