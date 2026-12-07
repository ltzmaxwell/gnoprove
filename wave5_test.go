package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWave5MultiFileOpaqueReach verifies that cross-file calls within a
// multi-file package are resolved by foreignObjKey rather than per-file
// *types.Func pointer identity, avoiding false "(a sibling stub)" opaque
// classifications and spurious slot_reentry() havocs.
func TestWave5MultiFileOpaqueReach(t *testing.T) {
	dir := t.TempDir()
	aPath := filepath.Join(dir, "a.gno")
	bPath := filepath.Join(dir, "b.gno")
	srcA := `package w5multi

type Box struct {
	val int
}

// @ requires b != nil && reads(b.val, 1/4)
// @ ensures  reads(b.val, 1/4) && result == (b.val == 0)
func (b *Box) IsZero() bool {
	return b.val == 0
}
`
	srcB := `package w5multi

// @ requires b != nil && reads(b.val, 1/2)
// @ ensures  reads(b.val, 1/2) && (result == 0 || result == 1)
func (b *Box) Sign() int {
	if b.IsZero() {
		return 0
	}
	return 1
}

// @ requires b != nil && reads(b.val, 1/2)
// @ ensures  reads(b.val, 1/2) && (result == 0 || result == 1)
func Check(b *Box) int {
	return b.Sign()
}
`
	if err := os.WriteFile(aPath, []byte(srcA), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bPath, []byte(srcB), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{aPath, bPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translation errors: %v", tr.errs)
	}
	if len(tr.opaqueSet) > 0 {
		t.Fatalf("expected empty opaqueSet for multi-file own calls, got %v", tr.opaqueSet)
	}
	if strings.Contains(vpr, "slot_reentry()") {
		t.Fatalf("unexpected slot_reentry() in pure multi-file package:\n%s", vpr)
	}
}

// TestWave5ForEachLocalSliceInLoop verifies that sugarEnv propagates inBody
// so `for each` inside a loop invariant resolves local slice variables.
func TestWave5ForEachLocalSliceInLoop(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "local.gno")
	src := `package w5loop

// @ requires n >= 0
// @ ensures  result >= 0
func Count(n int) int {
	xs := make([]int, n)
	sum := 0
	// @ invariant ownsAll(xs) && len(xs) == n && len(xs) <= cap(xs)
	// @ invariant for each k, x in xs: x == 0
	// @ invariant 0 <= i && i <= n && sum == 0
	for i := 0; i < n; i++ {
		sum += xs[i]
	}
	return sum
}
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translation errors: %v", tr.errs)
	}
	if !strings.Contains(vpr, "viewInt(xs)[k]") {
		t.Fatalf("expected desugared viewInt(xs)[k] in loop invariant:\n%s", vpr)
	}
}

// TestWave5GlobalSliceHeaderBounds verifies that readsAll/ownsAll on a
// package-level slice variable emits slice header bounds (slice_off >= 0 &&
// 0 <= slice_len <= slice_cap).
func TestWave5GlobalSliceHeaderBounds(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gslice.gno")
	src := `package w5gslice

var prefixes = []string{"a", "b"}

// @ requires readsAll(prefixes, 1/2)
// @ ensures  readsAll(prefixes, 1/2) && result >= 0
func Total() int {
	n := 0
	for _, p := range prefixes {
		n += len(p)
	}
	return n
}
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translation errors: %v", tr.errs)
	}
	want := "glob_prefixes().slice_off >= 0 && 0 <= glob_prefixes().slice_len && glob_prefixes().slice_len <= glob_prefixes().slice_cap"
	if !strings.Contains(vpr, want) {
		t.Fatalf("expected global slice header bounds %q in Viper output:\n%s", want, vpr)
	}
}

// TestWave5ImmutableGlobalSliceHeaderReentry verifies that immutableSliceHeader
// preserves an unexported, never-written, never-addressed package-level slice's
// header across re-entering calls, while continuing to reject exported or
// written slice globals.
func TestWave5ImmutableGlobalSliceHeaderReentry(t *testing.T) {
	tr := newTranslator("", nil)
	tr.globals = map[string]string{"written": "Ref"}

	if !tr.immutableSliceHeader("glob_prefixes().slice_arr") {
		t.Fatal("expected unexported unwritable glob_prefixes().slice_arr to be immutable")
	}
	if tr.immutableSliceHeader("glob_Prefixes().slice_arr") {
		t.Fatal("exported glob_Prefixes().slice_arr must not be treated as immutable")
	}
	if tr.immutableSliceHeader("glob_written().slice_arr") {
		t.Fatal("written global slice header must not be treated as immutable")
	}
	if tr.immutableSliceHeader("globals().glob_prefixes.slice_arr") {
		t.Fatal("globals()-stored slice header must not be treated as immutable")
	}
	tr.pkgRefused = true
	if tr.immutableSliceHeader("glob_prefixes().slice_arr") {
		t.Fatal("must not treat slice header as immutable when pkgRefused is true")
	}
}

// TestWave5Int256OpaqueCheck confirms the real upstream p/onbloc/int256/v0
// package translates cleanly with zero false opaqueSet entries when GNOROOT is set.
func TestWave5Int256OpaqueCheck(t *testing.T) {
	gnoroot := os.Getenv("GNOROOT")
	if gnoroot == "" {
		t.Skip("GNOROOT not set")
	}
	dir := filepath.Join(gnoroot, "examples/gno.land/p/onbloc/int256/v0")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".gno" && !strings.HasSuffix(e.Name(), "_test.gno") && !strings.HasSuffix(e.Name(), "_filetest.gno") {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	orig := sidecarSpecFlag
	sidecarSpecFlag = "examples/wave5/specs/int256.spec.gno"
	defer func() { sidecarSpecFlag = orig }()

	_, tr, err := translatePackage(files, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translation errors: %v", tr.errs)
	}
	if len(tr.opaqueSet) > 0 {
		t.Fatalf("unexpected opaqueSet: %v", tr.opaqueSet)
	}
}
