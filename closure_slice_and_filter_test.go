package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestClosureAppendSliceCapture checks that a lifted closure appending to a
// single-owner captured local slice includes slice header + element ownership
// inside ClosureEnv, and that unnamed slice returns (res0) are not exhaled at
// earlier dynamic calls during re-entrancy havoc.
func TestClosureAppendSliceCaptureAndUnnamedResultReentry(t *testing.T) {
	dir := t.TempDir()
	src := `package p

/*@
contract IterCb(k string) bool
  requires true
  ensures  true

assume func eachKey(cb func(string) bool)
  requires cb is IterCb()
@*/

// @ ensures result != nil && ownsAll(result)
func Keys() []string {
	out := make([]string, 0)
	eachKey(func(k string) bool {
		out = append(out, k)
		return false
	})
	return out
}
`
	f := filepath.Join(dir, "keys.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, err := translateFileForTest(f)
	if err != nil {
		t.Fatalf("translate failed: %v", err)
	}
	if !strings.Contains(vpr, "lit1_env_out.ptr_Ref.slice_arr") {
		t.Errorf("expected ClosureEnv to include captured slice ownership for append target, got:\n%s", vpr)
	}
	if strings.Contains(vpr, "exhale acc(res0.slice_") || strings.Contains(vpr, "perm(res0.slice_") {
		t.Errorf("unnamed return res0 must not be exhaled/inspected at earlier dynamic call:\n%s", vpr)
	}
}

// TestGhostParamShadowsPkgFunc checks that a ghost function/assume parameter
// sharing a name with a package function (e.g. `key`) is renamed in Viper
// and that specScope.with preserves the renaming inside quantifiers.
func TestGhostParamShadowsPkgFunc(t *testing.T) {
	dir := t.TempDir()
	src := `package p

/*@
pure func hasKey(key string) bool

assume func lookup(key string) bool
  ensures result == hasKey(key)
  ensures forall k string :: {hasKey(k)} k != key ==> hasKey(k) == hasKey(k)
@*/

func key(n int) string {
	return "k"
}

// @ ensures result == hasKey(s)
func Check(s string) bool {
	return lookup(s)
}
`
	f := filepath.Join(dir, "shadow.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, err := translateFileForTest(f)
	if err != nil {
		t.Fatalf("translate failed: %v", err)
	}
	if !strings.Contains(vpr, "key_p: Seq[Int]") {
		t.Errorf("expected ghost parameter `key` shadowing pkg func to rename to `key_p`:\n%s", vpr)
	}
}

// TestResultSliceOwnsAllIncludesBounds checks that `ensures ownsAll(result)` on
// a real function returning a slice emits `slice_off >= 0 && 0 <= slice_len <= slice_cap`,
// so callers can pass the returned slice directly into `append(f(), ...)`.
func TestResultSliceOwnsAllIncludesBounds(t *testing.T) {
	dir := t.TempDir()
	src := `package p

// @ ensures result != nil && ownsAll(result)
// @ ensures len(result) == 1
func MakePrefix() []byte {
	return []byte{1}
}

// @ ensures result != nil && ownsAll(result)
// @ ensures len(result) == 2
func Extend() []byte {
	return append(MakePrefix(), 2)
}
`
	f := filepath.Join(dir, "slice_res.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, err := translateFileForTest(f)
	if err != nil {
		t.Fatalf("translate failed: %v", err)
	}
	if !strings.Contains(vpr, "res0.slice_off >= 0 && 0 <= res0.slice_len && res0.slice_len <= res0.slice_cap") {
		t.Errorf("expected ownsAll(result) to include slice header bounds on res0:\n%s", vpr)
	}
}

// TestFuncFilterKeepsOnlyOwnedClosures checks that filterViperMethods keeps
// lifted closures owned by matched methods (and unowned/global closures) while
// omitting closures owned exclusively by excluded methods.
func TestFuncFilterKeepsOnlyOwnedClosures(t *testing.T) {
	vpr := `method Keep()
{
  inhale closureTag(tmp1) == 1
}

method Skip()
{
  inhale closureTag(tmp2) == 2
}

method lit1()
{
  assert true
}

method lit2()
{
  assert false
}

method lit3()
{
  assert true
}
`
	filt := parseFuncFilter("Keep")
	_, kept, total := filterViperMethods(vpr, filt, true)
	if total != 5 {
		t.Fatalf("total = %d, want 5", total)
	}
	got := strings.Join(kept, ",")
	if got != "Keep,lit1,lit3" {
		t.Fatalf("kept = %q, want %q (lit2 owned by excluded Skip must be omitted; unowned lit3 kept)", got, "Keep,lit1,lit3")
	}
}

// TestIsCurrentWithoutGhostTopRefusedCleanly checks that calling rlm.IsCurrent()
// inside an `assume func` contract (which has no ghost `top` parameter) returns
// a clean refusal instead of emitting unparseable Viper `(frameOf(rlm) == )`.
func TestIsCurrentWithoutGhostTopRefusedCleanly(t *testing.T) {
	dir := t.TempDir()
	src := `// PKGPATH: gno.land/r/test/p
package p

// @ use "std/realm"

/*@
assume func check(r realm)
  ensures r.IsCurrent()
@*/

func F(cur realm) {
	check(cur)
}
`
	f := filepath.Join(dir, "iscur.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, err := translateFileForTest(f)
	if err == nil {
		t.Fatalf("expected refusal for IsCurrent without ghost top, got valid output:\n%s", vpr)
	}
	if !strings.Contains(err.Error(), "IsCurrent reads the caller's frame") {
		t.Errorf("unexpected error: %v", err)
	}
	if strings.Contains(vpr, "== )") {
		t.Errorf("must never emit empty RHS `== )` in Viper:\n%s", vpr)
	}
}

// TestRealmRangeLoopAutoCarriesSliceStamp checks that a realm function ranging
// over a slice and appending to a local `var out []T` carries the realm
// ownership guard `(out.slice_len < out.slice_cap) ==> rlm(out) == 1` across
// loop iterations so append's write check succeeds without manual invariants.
func TestRealmRangeLoopAutoCarriesSliceStamp(t *testing.T) {
	dir := t.TempDir()
	src := `// PKGPATH: gno.land/r/test/p
package p

// @ requires readsAll(xs, 1/2)
// @ ensures  readsAll(xs, 1/2)
// @ ensures  result != nil ==> ownsAll(result)
func CopyNonEmpty(xs []string) []string {
	var out []string
	for _, s := range xs {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
`
	f := filepath.Join(dir, "rloop.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, err := translateFileForTest(f)
	if err != nil {
		t.Fatalf("translate failed: %v", err)
	}
	if !strings.Contains(vpr, "invariant (out.slice_len < out.slice_cap) ==> rlm(out) == 1") {
		t.Errorf("expected auto-carried slice stamp invariant in realm range loop:\n%s", vpr)
	}
}

func translateFileForTest(path string) (string, error) {
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		return vpr, err
	}
	if tr != nil && len(tr.errs) > 0 {
		return vpr, errors.New(strings.Join(tr.errs, "; "))
	}
	return vpr, nil
}
