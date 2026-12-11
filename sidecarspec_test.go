package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSidecarSpecFunctionMethodAndInvariant(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "counter.gno")
	specPath := filepath.Join(dir, "counter.spec.gno")

	targetSrc := `package counter

var count int

type Box struct {
	val int
}

func Increment(n int) int {
	count = count + n
	return count
}

func (b *Box) Add(delta int) int {
	b.val = b.val + delta
	return b.val
}
`
	specSrc := `package counter

// @ invariant count >= 0

// @ requires n >= 0
// @ ensures result == old(count) + n
func Increment(n int) int

// @ requires b != nil && acc(b.val) && delta >= 0
// @ ensures  acc(b.val) && b.val == old(b.val) + delta
func (b *Box) Add(delta int) int
`
	if err := os.WriteFile(targetPath, []byte(targetSrc), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, []byte(specSrc), 0644); err != nil {
		t.Fatal(err)
	}

	orig := sidecarSpecFlag
	sidecarSpecFlag = specPath
	defer func() { sidecarSpecFlag = orig }()

	vpr, tr, err := translatePackage([]string{targetPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", tr.errs)
	}
	wantSubstrings := []string{
		"requires n >= 0",
		"ensures res0 == old(globals().glob_count) + n",
		"requires globals().glob_count >= 0",
		"ensures globals().glob_count >= 0",
		"requires b != null && acc(b.Box_val) && delta >= 0",
		"ensures acc(b.Box_val) && b.Box_val == old(b.Box_val) + delta",
	}
	for _, want := range wantSubstrings {
		if !strings.Contains(vpr, want) {
			t.Errorf("expected Viper output to contain %q, got:\n%s", want, vpr)
		}
	}
}

func TestSidecarSpecUnknownFunctionError(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "a.gno")
	specPath := filepath.Join(dir, "a.spec.gno")

	if err := os.WriteFile(targetPath, []byte("package a\nfunc F() int { return 1 }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, []byte("package a\n// @ ensures result == 1\nfunc DoesNotExist() int\n"), 0644); err != nil {
		t.Fatal(err)
	}

	orig := sidecarSpecFlag
	sidecarSpecFlag = specPath
	defer func() { sidecarSpecFlag = orig }()

	_, tr, err := translatePackage([]string{targetPath}, false)
	if err != nil {
		t.Fatalf("translatePackage unexpected err: %v", err)
	}
	found := false
	for _, e := range tr.errs {
		if strings.Contains(e, "DoesNotExist") && strings.Contains(e, "not found") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected error for unknown function DoesNotExist, got tr.errs=%v", tr.errs)
	}
}

func TestSidecarSpecUseAndGhostBlock(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "splitter.gno")
	specPath := filepath.Join(dir, "splitter.spec.gno")

	targetSrc := `package splitter

import "strings"

func Parts(s string) []string {
	return strings.Split(s, "/")
}
`
	specSrc := `package splitter

// @ use "std/slicesplit"

/*@
pure func nonNeg(n int) bool {
	n >= 0
}
@*/

// @ ensures ownsAll(result) && nonNeg(len(result)) && len(result) <= cap(result)
func Parts(s string) []string
`
	if err := os.WriteFile(targetPath, []byte(targetSrc), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, []byte(specSrc), 0644); err != nil {
		t.Fatal(err)
	}

	orig := sidecarSpecFlag
	sidecarSpecFlag = specPath
	defer func() { sidecarSpecFlag = orig }()

	vpr, tr, err := translatePackage([]string{targetPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", tr.errs)
	}
	if !strings.Contains(vpr, "function nonNeg(") {
		t.Errorf("expected sidecar ghost block function nonNeg in Viper output")
	}
	if strings.Count(vpr, "method strings_Split(") != 1 {
		t.Errorf("expected exactly 1 strings_Split stub (deduplicated override), got %d", strings.Count(vpr, "method strings_Split("))
	}
	if !strings.Contains(vpr, "res0.slice_len <= res0.slice_cap") {
		t.Errorf("expected std/slicesplit postcondition len <= cap on strings_Split stub")
	}
}

func TestSidecarSpecLoopInvariant(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "search.gno")
	specPath := filepath.Join(dir, "search.spec.gno")

	targetSrc := `package search

func Find(n int) int {
	lo := 0
	hi := n
	for lo < hi {
		lo = lo + 1
	}
	return lo
}
`
	specSrc := `package search

// @ requires n >= 0
// @ ensures result == n
func Find(n int) int {
	// @ invariant 0 <= lo && lo <= hi && hi == n
	// @ decreases hi - lo
	for {
	}
}
`
	if err := os.WriteFile(targetPath, []byte(targetSrc), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, []byte(specSrc), 0644); err != nil {
		t.Fatal(err)
	}

	orig := sidecarSpecFlag
	sidecarSpecFlag = specPath
	defer func() { sidecarSpecFlag = orig }()

	vpr, tr, err := translatePackage([]string{targetPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", tr.errs)
	}
	for _, want := range []string{
		"invariant 0 <= lo && lo <= hi && hi == n",
		"decreases hi - lo",
	} {
		if !strings.Contains(vpr, want) {
			t.Errorf("expected Viper output to contain %q, got:\n%s", want, vpr)
		}
	}
}

func TestSidecarSpecLoopMismatchError(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "noloop.gno")
	specPath := filepath.Join(dir, "noloop.spec.gno")

	if err := os.WriteFile(targetPath, []byte("package noloop\nfunc F() int { return 1 }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	specSrc := `package noloop
func F() int {
	// @ invariant true
	for {}
}
`
	if err := os.WriteFile(specPath, []byte(specSrc), 0644); err != nil {
		t.Fatal(err)
	}

	orig := sidecarSpecFlag
	sidecarSpecFlag = specPath
	defer func() { sidecarSpecFlag = orig }()

	_, tr, err := translatePackage([]string{targetPath}, false)
	if err != nil {
		t.Fatalf("translatePackage unexpected err: %v", err)
	}
	found := false
	for _, e := range tr.errs {
		if strings.Contains(e, "loop") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected error for sidecar loop mismatch, got tr.errs=%v", tr.errs)
	}
}

func TestAssumeFuncSliceResultBounds(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "sliceassume.gno")
	specPath := filepath.Join(dir, "sliceassume.spec.gno")

	targetSrc := `package sliceassume

import "strings"

func SplitIt(s string) []string {
	return strings.Split(s, ",")
}
`
	specSrc := `package sliceassume

/*@
assume func strings.Split(s string, sep string) []string
  ensures result != nil && readsAll(result, 1/2)
@*/

// @ ensures result != nil && readsAll(result, 1/2)
func SplitIt(s string) []string
`
	if err := os.WriteFile(targetPath, []byte(targetSrc), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, []byte(specSrc), 0644); err != nil {
		t.Fatal(err)
	}

	orig := sidecarSpecFlag
	sidecarSpecFlag = specPath
	defer func() { sidecarSpecFlag = orig }()

	vpr, tr, err := translatePackage([]string{targetPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", tr.errs)
	}
	want := "res0.slice_off >= 0 && 0 <= res0.slice_len && res0.slice_len <= res0.slice_cap"
	if !strings.Contains(vpr, want) {
		t.Errorf("expected assume func slice result to carry header bounds %q, got:\n%s", want, vpr)
	}
}

// TestSidecarGenesisInvariantSplitAndNoSpace guards Finding #1 (false proof):
// comma-separated `-spec a,b` and no-space `//@` sidecars must still trigger
// initGenesis and synthesize `method init` to check startup invariants.
func TestSidecarGenesisInvariantSplitAndNoSpace(t *testing.T) {
	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "vault.gno")
	spec1Path := filepath.Join(dir, "vault.spec.gno")
	extraPath := filepath.Join(dir, "extra.spec.gno")
	nospacePath := filepath.Join(dir, "vault_nospace.spec.gno")

	vaultSrc := "package vault\n\nvar reserve = 100\n\nfunc Reserve() int { return reserve }\n"
	spec1Src := "package vault\n\n// @ invariant reserve == 0\n\n// @ ensures result == 0\nfunc Reserve() int\n"
	extraSrc := "package vault\n"
	nospaceSrc := "package vault\n\n//@ invariant reserve == 0\n\n//@ ensures result == 0\nfunc Reserve() int\n"

	for p, s := range map[string]string{
		vaultPath:   vaultSrc,
		spec1Path:   spec1Src,
		extraPath:   extraSrc,
		nospacePath: nospaceSrc,
	} {
		if err := os.WriteFile(p, []byte(s), 0644); err != nil {
			t.Fatal(err)
		}
	}

	orig := sidecarSpecFlag
	defer func() { sidecarSpecFlag = orig }()

	for _, tc := range []struct {
		name string
		spec string
	}{
		{"comma_split", spec1Path + "," + extraPath},
		{"no_space_comment", nospacePath},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sidecarSpecFlag = tc.spec
			vpr, tr, err := translatePackage([]string{vaultPath}, false)
			if err != nil {
				t.Fatalf("translatePackage failed: %v", err)
			}
			if len(tr.errs) > 0 {
				t.Fatalf("unexpected translator errors: %v", tr.errs)
			}
			if !strings.Contains(vpr, "method init(") {
				t.Errorf("expected synthesized `method init` to check genesis invariant, got:\n%s", vpr)
			}
			if !strings.Contains(vpr, "globals().glob_reserve := 100") {
				t.Errorf("expected init to execute package initializer `reserve = 100`, got:\n%s", vpr)
			}
		})
	}
}

// TestRefuseBodilessPureFuncPointerNoFootprint guards Finding #2 (false proof):
// a bodiless pure func taking a pointer/slice/map without an acc(...) footprint
// ignores in-place mutations in Viper and must be refused.
func TestRefuseBodilessPureFuncPointerNoFootprint(t *testing.T) {
	dir := t.TempDir()
	src := `package p

type Box struct {
	n int
}

/*@
pure func boxVal(b *Box) int
@*/

// @ requires b != nil && boxVal(b) == 5
// @ ensures  boxVal(b) == 5
func Bump(b *Box) {
	b.n = b.n + 1
}
`
	p := filepath.Join(dir, "box.gno")
	if err := os.WriteFile(p, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{p}, false)
	if err != nil {
		t.Fatalf("translatePackage unexpected err: %v", err)
	}
	found := false
	for _, e := range tr.errs {
		if strings.Contains(e, "takes heap-reaching parameter(s) b outside any required acc(...)") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected refusal for bodiless pure func over *Box without acc(...) footprint, got tr.errs=%v", tr.errs)
	}
}
