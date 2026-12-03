package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestGhostNestedOpenerRefused pins T325 A239: a `/*@ ... @*/` block that
// holds another `/*@` opener is author text the ghost parser cannot model.
// Dropping the line silently emitted `function limit(): Int { 1 }` from a
// body whose real text had vanished; the block is refused instead.
func TestGhostNestedOpenerRefused(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"v.gno": "package a\n\n/*@\npure func limit() int {\n/*@ 100 -\n  1\n}\n@*/\n\n" +
			"// @ ensures result == limit()\nfunc F() int { return 1 }\n",
	})
	vpr, tr, err := translatePackage([]string{filepath.Join(dir, "v.gno")}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if got := strings.Join(tr.refusals(), "\n"); !strings.Contains(got, "a ghost block opens another") {
		t.Fatalf("nested opener was not refused: %v", tr.refusals())
	}
	if strings.Contains(vpr, "function limit(): Int") {
		t.Errorf("the dropped body text was emitted as a model function:\n%s", vpr)
	}
}
