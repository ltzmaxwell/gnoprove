package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReproGenerationFromCounterexample(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.gno")
	if err := os.WriteFile(path, []byte(cxSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	sc := cxScopeOf([]string{path})
	vpr := "method Owner_Bump(o: Ref, x: Int, xs: Ref) returns (res0: Int)\n  ensures res0 > x\n{\n}\n"
	errLine := "  [0] Postcondition of Owner_Bump might not hold. Assertion res0 > x might not hold. (p.vpr@2.11--2.19)"
	lines := strings.Split(cxModelText, "\n")

	rc, ok := extractReproCase(sc, vpr, errLine, lines)
	if !ok {
		t.Fatal("extractReproCase returned false")
	}
	if rc.Method != "Owner_Bump" || rc.Receiver == nil || rc.Receiver.Name != "o" {
		t.Fatalf("unexpected repro case: %+v", rc)
	}

	outPath, err := writeReproFile(path, []string{path}, []reproCase{rc})
	if err != nil {
		t.Fatalf("writeReproFile: %v", err)
	}
	if !strings.HasSuffix(outPath, "_repro_test.gno") {
		t.Errorf("unexpected repro path: %s", outPath)
	}
	b, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, want := range []string{
		"package p",
		"func TestRepro_Owner_Bump_L7(t *testing.T)",
		"count = 3",
		"o := &Owner{field: 1}",
		"x := 9",
		"xs := make([]int, 3)",
		"o.Bump(x, xs)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("generated repro test lacks %q:\n%s", want, text)
		}
	}
	// Ensure valid Go/Gno AST.
	fset := token.NewFileSet()
	if _, err := parser.ParseFile(fset, outPath, text, parser.ParseComments); err != nil {
		t.Errorf("repro file did not parse: %v", err)
	}
}

func TestZeroGnoLiteralAddress(t *testing.T) {
	if got := zeroGnoLiteral("address"); got != `address("")` {
		t.Errorf("zeroGnoLiteral(address) = %q, want address(\"\")", got)
	}
}
