package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBlindAuditR8_J1_StaleRefAliasAcrossDeferAndSwitchBreak pins that:
// 1. runDefers clears t.refAlias so an early return before `p = &g` does not
//    read `globals().glob_g.S_X` inside the deferred closure.
// 2. switchStmt clears t.refAlias for any clause where f.brkUsed is true so a
//    `break` before `p = &g` does not leak `t.refAlias["p"]` after the switch.
func TestBlindAuditR8_J1_StaleRefAliasAcrossDeferAndSwitchBreak(t *testing.T) {
	t.Run("defer_early_return_clears_refAlias", func(t *testing.T) {
		dir := t.TempDir()
		src := `package bad

type S struct { X int }
var g S
func Touch() { g.X = 1 }

// @ ensures res == g.X
func BadDefer(flag bool) (res int) {
	other := &S{X: 42}
	p := other
	defer func() {
		res = p.X
	}()
	if flag {
		return
	}
	p = &g
	return
}
`
		path := filepath.Join(dir, "bad.gno")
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
		b := body(vpr, "method BadDefer(")
		if strings.Contains(b, ":= globals().glob_g.S_X") {
			t.Fatalf("stale refAlias leaked into runDefers:\n%s", b)
		}
		if !strings.Contains(b, ":= p.S_X") {
			t.Fatalf("expected defer to read p.S_X, got:\n%s", b)
		}
	})

	t.Run("switch_break_clears_refAlias", func(t *testing.T) {
		dir := t.TempDir()
		src := `package bad

type S struct { X int }
var g S
func Touch() { g.X = 1 }

// @ ensures res == g.X
func BadSwitch(flag bool) (res int) {
	other := &S{X: 42}
	p := other
	switch {
	default:
		if flag {
			break
		}
		p = &g
	}
	return p.X
}
`
		path := filepath.Join(dir, "bad.gno")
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
		b := body(vpr, "method BadSwitch(")
		if strings.Contains(b, "res := globals().glob_g.S_X") {
			t.Fatalf("stale refAlias leaked past switch break:\n%s", b)
		}
		if !strings.Contains(b, "res := p.S_X") {
			t.Fatalf("expected post-switch read p.S_X, got:\n%s", b)
		}
	})
}

// TestBlindAuditR8_J3_PureNopanicEmptyStructDerefRefused pins that a pure
// nopanic function dereferencing a pointer to a zero-field struct (`*Empty`)
// is refused rather than silently emitting Empty_v_mk() with no nil check.
func TestBlindAuditR8_J3_PureNopanicEmptyStructDerefRefused(t *testing.T) {
	dir := t.TempDir()
	src := `package bad

type Empty struct{}

// @ pure
// @ nopanic
func (e Empty) Zero() int { return 0 }

// @ pure
// @ nopanic
func Boom(p *Empty) int { return p.Zero() }

// @ nopanic
func Caller() int { return Boom(nil) }
`
	path := filepath.Join(dir, "bad.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	refs := strings.Join(tr.refusals(), "\n")
	if !strings.Contains(refs, "pointer dereference in pure function") {
		t.Fatalf("expected nopanic refusal for *Empty dereference in pure function, got:\n%s", refs)
	}
}

// TestBlindAuditR8_J4_GenInlineDoesNotDuplicateAllocatingArg pins that
// geninline does not call-by-name substitute an allocating argument (`&S{X: 1}`)
// into a parameter referenced more than once (`p == p`), which previously
// created two distinct heap objects and proved `ok == false`.
func TestBlindAuditR8_J4_GenInlineDoesNotDuplicateAllocatingArg(t *testing.T) {
	dir := t.TempDir()
	src := `// @ invariant ok == false
package bad

type S struct { X int }

func same(p *S) bool { return p == p }

var ok = same(&S{X: 1})

func init() {}

// @ ensures res == false
func Get() (res bool) { return ok }
`
	path := filepath.Join(dir, "bad.gno")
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
	initBody := body(vpr, "method init(")
	if strings.Count(initBody, "new(S_X)") >= 2 {
		t.Fatalf("geninline duplicated allocating argument &S{X: 1} in init():\n%s", initBody)
	}
}

// TestBlindAuditR8_J5_SameShapePointerConversionExposedInvariantAndImmutable pins
// that exposing a same-shape sibling struct `*B` (`Make(v) *B`, `Leak() *B`)
// prevents `a.x` from being treated as immutable across re-entry (`immutableStructField`
// checks all same-shape sibling names so `p.a_x` is havocked across `cb()`).
func TestBlindAuditR8_J5_SameShapePointerConversionExposedInvariantAndImmutable(t *testing.T) {
	dir := t.TempDir()
	src := `// PKGPATH: gno.land/p/test/victim5p
package victim5p

type a struct { x int }
type B struct { x int }

func Make(v int) *B { return &B{x: v} }
func Wrap(p *a) *B { return (*B)(p) }

// @ requires p != nil && owns(p.x) && cb != nil
// @ ensures  p != nil && owns(p.x)
// @ ensures  res == old(p.x)
func Check(p *a, cb func()) (res int) {
	cb()
	return p.x
}
`
	path := filepath.Join(dir, "bad.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	if refs := strings.Join(tr.refusals(), "\n"); !strings.Contains(refs, "converting a *a to *B is unsupported") {
		t.Fatalf("the conversion is not refused: %v", refs)
	}
	if tr.immutableStructField("p.a_x") {
		t.Fatalf("expected immutableStructField(p.a_x) == false when same-shape sibling B is externally addressable")
	}
	b := body(vpr, "method Check(")
	if !strings.Contains(b, "exhale acc(p.a_x") && !strings.Contains(b, "exhale acc(p.B_x") {
		t.Fatalf("expected Check to havoc p.x across cb() because same-shape B is externally addressable, got:\n%s", b)
	}
}

// TestBlindAuditR8_J6_ExportedPointerGlobalsNotAssumedDistinct pins that
// unaliasedGlobal returns false for exported pointer/map globals so
// refuseAliasedGlobalGrants refuses assuming G1 != G2 with zero premises.
func TestBlindAuditR8_J6_ExportedPointerGlobalsNotAssumedDistinct(t *testing.T) {
	dir := t.TempDir()
	src := `package bad

type S struct { X int }
var G1 = &S{X: 1}
var G2 = &S{X: 2}

// @ requires G1 != nil && G2 != nil && owns(G1.X) && owns(G2.X)
// @ ensures G1 != nil && G2 != nil && owns(G1.X) && owns(G2.X)
// @ ensures res == 1
func Bad() (res int) {
	G1.X = 1
	G2.X = 2
	return G1.X
}
`
	path := filepath.Join(dir, "bad.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	refs := strings.Join(tr.refusals(), "\n")
	if !strings.Contains(refs, "requires over G1 and G2 is unsupported") {
		t.Fatalf("expected exported pointer globals G1/G2 to be refused as potentially aliased, got:\n%s", refs)
	}
}

// TestBlindAuditR8_J7_ParamNamedQ1NotDroppedByParamAliasPremises pins that a
// real user parameter named `q1` (which matches `\bq\d+\b`) is not mistaken for
// a forall-bound quantifier variable and still earns a separation premise.
func TestBlindAuditR8_J7_ParamNamedQ1NotDroppedByParamAliasPremises(t *testing.T) {
	dir := t.TempDir()
	src := `package bad

// @ requires m != nil && q1 != nil && owns(m) && owns(q1)
// @ ensures m != nil && q1 != nil && owns(m) && owns(q1)
// @ ensures res == 1
func Bad(m map[int]int, q1 map[int]int) (res int) {
	m[0] = 1
	q1[0] = 2
	return m[0]
}
`
	path := filepath.Join(dir, "bad.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	if refs := tr.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals: %v", refs)
	}
	premises := strings.Join(tr.premises, "\n")
	if !strings.Contains(premises, "separation: m != q1 assumed by Bad") && !strings.Contains(premises, "separation: q1 != m assumed by Bad") {
		t.Fatalf("expected separation premise between m and q1, got premises:\n%s", premises)
	}
}
