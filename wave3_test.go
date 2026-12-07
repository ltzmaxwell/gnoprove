package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportAliasMatchesCanonicalSpeclib(t *testing.T) {
	src := `package p

import str "strings"

// @ ensures result == strings.HasPrefix(s, "a")
func StartsWithA(s string) bool {
	return str.HasPrefix(s, "a")
}
`
	f := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if refs := tr.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals: %v", refs)
	}
	if !strings.Contains(vpr, "strings_HasPrefix(") {
		t.Errorf("expected aliased call str.HasPrefix to resolve to strings_HasPrefix:\n%s", vpr)
	}
	if strings.Contains(vpr, "method str_HasPrefix(") {
		t.Errorf("unexpected duplicate stub str_HasPrefix:\n%s", vpr)
	}
}

func TestLoopDecreasesTranslatesLen(t *testing.T) {
	src := `package p

// @ ensures result >= 0
func Scan(s string) int {
	i := 0
	// @ invariant 0 <= i && i <= len(s)
	// @ decreases len(s) - i
	for i < len(s) {
		i = i + 1
	}
	return i
}
`
	f := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if refs := tr.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals: %v", refs)
	}
	if !strings.Contains(vpr, "decreases |s| - i") {
		t.Errorf("expected `decreases |s| - i` in Viper output, got:\n%s", vpr)
	}
	if strings.Contains(vpr, "decreases len(") {
		t.Errorf("untranslated `decreases len(` leaked into Viper output:\n%s", vpr)
	}
}

func TestValueStructSliceFieldPermission(t *testing.T) {
	src := `package p

type Box struct {
	vals []int
	n    int
}

// @ requires readsAll(b.vals, 1/2)
// @ ensures  readsAll(b.vals, 1/2) && result >= 0
func (b Box) Count() int {
	return len(b.vals)
}
`
	f := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if refs := tr.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals on value-struct slice field: %v", refs)
	}
	if !strings.Contains(vpr, "b.Box_v_vals.slice_len") {
		t.Errorf("expected slice header access on value struct field:\n%s", vpr)
	}

	// Scalar field on value struct must still refuse acc(b.n).
	badSrc := `package p

type Box struct {
	n int
}

// @ requires acc(b.n)
func (b Box) Bad() int {
	return b.n
}
`
	f2 := filepath.Join(t.TempDir(), "bad.gno")
	if err := os.WriteFile(f2, []byte(badSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr2, err := translatePackage([]string{f2}, false)
	if err != nil {
		t.Fatalf("translate bad: %v", err)
	}
	if !strings.Contains(strings.Join(tr2.refusals(), "\n"), "is not a location") {
		t.Errorf("expected scalar ADT field acc refusal, got %v", tr2.refusals())
	}
}

func TestBuildLocalRenamesSiblingTypeConflict(t *testing.T) {
	src := `package p

// @ ensures result >= 0
func Sibling(flag bool) int {
	if flag {
		value := "hello"
		if len(value) > 0 {
			return len(value)
		}
	}
	if !flag {
		value := 42
		return value
	}
	return 0
}
`
	f := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if refs := tr.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals on sibling-scope local type conflict: %v", refs)
	}
	if !strings.Contains(vpr, "var value: Seq[Int]") || !strings.Contains(vpr, "var value_s2: Int") {
		t.Errorf("expected alpha-renamed locals `value: Seq[Int]` and `value_s2: Int`, got:\n%s", vpr)
	}
}

func TestUnnamedProseStringBudget(t *testing.T) {
	src := `package p

// @ ensures len(result) > 0
func Render() string {
	out := "First long markdown prose line exceeding forty-eight bytes in length.\n"
	out += "Second long markdown prose line exceeding forty-eight bytes in length.\n"
	out += "Third long markdown prose line exceeding forty-eight bytes in length.\n"
	out += "Fourth long markdown prose line exceeding forty-eight bytes in length.\n"
	out += "Fifth long markdown prose line exceeding forty-eight bytes in length.\n"
	return out
}
`
	f := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if refs := tr.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals: %v", refs)
	}
	if strings.Contains(vpr, "ensures result[0] ==") {
		t.Errorf("expected prose-heavy unnamed literals over budget to omit per-byte axioms:\n%s", vpr)
	}
	if !strings.Contains(vpr, "ensures |result| == 70") {
		t.Errorf("expected length axiom `ensures |result| == 70` to be preserved:\n%s", vpr)
	}
}
