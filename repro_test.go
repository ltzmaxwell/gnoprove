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

func TestReproCrossingRealmAndContractAssertion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vesting.gno")
	src := `package grant_vesting

var totalGrant, claimed int64
var revoked bool

func Revoke(_ realm, height int64) int64 {
	totalGrant = 0
	revoked = true
	return 6754
}
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	sc := cxScopeOf([]string{path})
	vpr := "method Revoke(height: Int) returns (res0: Int)\n  ensures globals().glob_claimed <= globals().glob_totalGrant\n{\n}\n"
	errLine := "  [0] Postcondition of Revoke might not hold. Assertion globals().glob_claimed <= globals().glob_totalGrant might not hold. (vesting.vpr@2.11--2.60)"
	modelLines := []string{
		"   Store: ",
		"Variable Name: height, Value: 0, Type: Int",
		"Variable Name: res0, Value: 6754, Type: Int",
		"   current Heap: ",
		"Field Entry: $Ref!val!9.glob_totalGrant --> (Value: 0, Type: Int, Perm: 1/1)",
		"Field Entry: $Ref!val!9.glob_claimed --> (Value: 6754, Type: Int, Perm: 1/1)",
		"Field Entry: $Ref!val!9.glob_revoked --> (Value: true, Type: Bool, Perm: 1/1)",
		"   old Heap: ",
		"Field Entry: $Ref!val!9.glob_totalGrant --> (Value: 6754, Type: Int, Perm: 1/1)",
		"Field Entry: $Ref!val!9.glob_claimed --> (Value: 6754, Type: Int, Perm: 1/1)",
		"Field Entry: $Ref!val!9.glob_revoked --> (Value: false, Type: Bool, Perm: 1/1)",
	}

	rc, ok := extractReproCase(sc, vpr, errLine, modelLines)
	if !ok {
		t.Fatal("extractReproCase returned false")
	}
	if !rc.IsCrossing {
		t.Errorf("expected IsCrossing=true for func Revoke(_ realm, ...)")
	}
	if rc.CheckExpr != "claimed <= totalGrant" {
		t.Errorf("CheckExpr = %q, want %q", rc.CheckExpr, "claimed <= totalGrant")
	}
	text := renderReproTest("grant_vesting", []reproCase{rc})
	for _, want := range []string{
		"func TestRepro_Revoke_L6(cur realm, t *testing.T)",
		"Revoke(cross(cur), height)",
		"if !(claimed <= totalGrant)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("generated realm repro missing %q:\n%s", want, text)
		}
	}
	fset := token.NewFileSet()
	if _, err := parser.ParseFile(fset, "vesting_repro_test.gno", text, parser.ParseComments); err != nil {
		t.Errorf("realm repro test failed to parse: %v\n%s", err, text)
	}
}
