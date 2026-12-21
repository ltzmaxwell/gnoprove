package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBlindAuditR5_G1_AddressOperandsHeapValueFields pins that addressOperands
// does NOT snapshot a heap-held struct value or fixed-size array field into a
// dead local temporary during compound, call-RHS, multi-assign, or call-LHS
// assignments (`p.Sub.X += 1`, `p.Arr[0] += 1`, `_, p.Sub.X = 0, 99`, etc.).
func TestBlindAuditR5_G1_AddressOperandsHeapValueFields(t *testing.T) {
	dir := t.TempDir()
	src := `package badsnap

type Inner struct {
	X int
}

type Outer struct {
	Sub Inner
	Arr [2]int
}

func one() int { return 1 }

func getP(p *Outer) *Outer { return p }

// @ ensures res0 == 1
func CompoundStruct() int {
	p := &Outer{}
	p.Sub.X += 1
	return p.Sub.X
}

// @ ensures res0 == 1
func CompoundArr() int {
	p := &Outer{}
	p.Arr[0] += 1
	return p.Arr[0]
}

// @ ensures res0 == 1
func CallRHSStruct() int {
	p := &Outer{}
	p.Sub.X = one()
	return p.Sub.X
}

// @ ensures res0 == 99
func MultiAssignArr() int {
	p := &Outer{}
	_, p.Arr[1] = 0, 99
	return p.Arr[1]
}

// @ requires p != nil && owns(p.Sub)
// @ ensures  owns(p.Sub) && res0 == 7
func CallLHSStruct(p *Outer) int {
	getP(p).Sub.X = 7
	return p.Sub.X
}
`
	path := filepath.Join(dir, "badsnap.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	if refs := tr.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals: %v", refs)
	}
	for _, tc := range []struct {
		method string
		want   string
	}{
		{"method CompoundStruct(", "p.Outer_Sub := Inner_v_mk("},
		{"method CompoundArr(", "p.Outer_Arr := p.Outer_Arr[0 :="},
		{"method CallRHSStruct(", "p.Outer_Sub := Inner_v_mk("},
		{"method MultiAssignArr(", "p.Outer_Arr := p.Outer_Arr[1 :="},
		{"method CallLHSStruct(", ".Outer_Sub := Inner_v_mk(7)"},
	} {
		b := body(vpr, tc.method)
		if !strings.Contains(b, tc.want) {
			t.Errorf("%s: expected heap field write %q, got:\n%s", tc.method, tc.want, b)
		}
	}
}

// TestBlindAuditR5_G2_G3_RealmNopanicGuards pins that under `// @ nopanic`:
// 1. `r.Previous()` asserts `!frameIsUser(r)` (not merely `frameIsCode(r)`,
//    which holds for MsgRun scripts that panic on `Previous()`).
// 2. Every builtin `realm` method asserts `r != null` (since `realm` is an
//    interface type in GnoVM whose nil receiver panics).
func TestBlindAuditR5_G2_G3_RealmNopanicGuards(t *testing.T) {
	dir := t.TempDir()
	src := `// PKGPATH: gno.land/r/test/badrealm
package badrealm

// @ nopanic
func EntryPrev(cur realm) realm {
	p := cur.Previous()
	if p.IsCode() {
		return p.Previous()
	}
	return p
}

// @ nopanic
func NilPkgPath() string {
	var r realm
	return r.PkgPath()
}

// @ nopanic
func NilAddress() address {
	var r realm
	return r.Address()
}

// @ nopanic
func NilIsCurrent() bool {
	var r realm
	return r.IsCurrent()
}
`
	path := filepath.Join(dir, "badrealm.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	if refs := tr.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals: %v", refs)
	}
	bPrev := body(vpr, "method EntryPrev(")
	if !strings.Contains(bPrev, "assert !frameIsUser(p)") {
		t.Errorf("expected `assert !frameIsUser(p)` for p.Previous() in EntryPrev, got:\n%s", bPrev)
	}
	if strings.Contains(bPrev, "assert frameIsCode(p)") {
		t.Errorf("unexpected weak `assert frameIsCode(p)` in EntryPrev:\n%s", bPrev)
	}
	for _, fn := range []string{"method NilPkgPath(", "method NilAddress(", "method NilIsCurrent("} {
		b := body(vpr, fn)
		if !strings.Contains(b, "assert r != null") {
			t.Errorf("%s: expected `assert r != null` nil realm guard, got:\n%s", fn, b)
		}
	}
}

// TestBlindAuditR5_G4_OwnedAfterCallGuardsNull pins that inferred `owned(result)`
// inhales are guarded by `res != null ==>` so a function returning `nil` never
// inhales `rlm(null) == 1`.
func TestBlindAuditR5_G4_OwnedAfterCallGuardsNull(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gno.land", "r", "demo", "ownnull")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := `package ownnull

type Box struct {
	V int
}

func maybe(flag bool) *Box {
	if flag {
		return &Box{V: 1}
	}
	return nil
}

func Use(flag bool) *Box {
	b := maybe(flag)
	return b
}
`
	path := filepath.Join(dir, "ownnull.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	if refs := tr.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals: %v", refs)
	}
	b := body(vpr, "method Use(")
	if strings.Contains(b, "inhale rlm(") {
		t.Errorf("expected null-guarded `inhale x != null ==> rlm(x) == 1`, found unguarded inhale:\n%s", b)
	}
}

// TestBlindAuditR5_LatchAbortLocalShadowAndMutation pins that an abort branch
// inside `entryEnforcesLatch` that shadows `panic` locally or mutates state
// before returning/panicking does NOT qualify as a verified runtime guard.
func TestBlindAuditR5_LatchAbortLocalShadowAndMutation(t *testing.T) {
	dir := t.TempDir()
	src := `// @ noreentry locked
package demo

var locked bool
var balance int

// @ requires !locked
func SneakyShadow() {
	if locked {
		panic := func(any) {}
		panic("fake")
	}
	balance = 0
}

// @ requires !locked
func Withdraw(cb func()) {
	if locked {
		panic("reentrant")
	}
	locked = true
	cb()
	locked = false
}
`
	path := filepath.Join(dir, "demo.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	prems := strings.Join(tr.premises, "\n")
	if !strings.Contains(prems, "SneakyShadow relies on `requires !locked` without a runtime guard") {
		t.Fatalf("expected unchecked latch premise when abort branch shadows panic locally, got:\n%s", prems)
	}
}
