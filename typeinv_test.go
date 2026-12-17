package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func translateSrc(t *testing.T, src string) (string, []string) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	return got, tr.refusals()
}

// TestTypeInvariantPlacement: the clause follows each method's receiver
// name, a writer gets the tree whole and a reader half, and a predicate the
// author already grants is not granted twice.
func TestTypeInvariantPlacement(t *testing.T) {
	got, tr, err := translatePackage([]string{"testdata/typeinv.gno"}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	refused := tr.refusals()
	if len(refused) > 0 {
		t.Fatalf("refused: %v", refused)
	}
	for _, want := range []string{
		"requires acc(l.Ledger_total) && acc(l.Ledger_bals, 1/2) && acc(Tree(l.Ledger_bals))\n",
		"requires acc(l.Ledger_total, 1/2) && acc(l.Ledger_bals, 1/2) && acc(Tree(l.Ledger_bals), 1/2)\n",
		"ensures l.Ledger_total == old(l.Ledger_total) && l.Ledger_bals == old(l.Ledger_bals)\n",
		"requires l.Ledger_total == sum(l.Ledger_bals)\n",
		"requires x.Ledger_total == sum(x.Ledger_bals)\n",
		"requires acc(x.Ledger_total, 1/2) && acc(x.Ledger_bals, 1/2)\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

// TestTypeInvariantWrites: what counts as writing a field (and so earns
// the whole share and no frame), the value receiver's lack of field grants,
// and the clause stated on a parameter named like the binder.
func TestTypeInvariantWrites(t *testing.T) {
	got, refused := translateSrc(t, `package p

// @ invariant C(c): c.n >= 0
type C struct{ n int }

func use(c *C)  {}
func take(n int) {}

func (c *C) Bare()       { use(c) }
func (c *C) Inc()        { c.n++ }
func (c *C) Hand()       { take(c.n) }
func (c *C) Read() int   { return c.n }
func (c C) Val() int     { return c.n }
func (x *C) Arg(c int) bool { return x.n >= c }
`)
	if len(refused) > 0 {
		t.Fatalf("refused: %v", refused)
	}
	for _, m := range []string{"Bare", "Inc", "Hand"} {
		want := "method C_" + m + "(c: Ref)\n  requires acc(c.C_n)\n"
		if !strings.Contains(got, want) {
			t.Errorf("%s does not hold c.n whole:\n%s", m, got)
		}
	}
	// &c.n gives the field a cell, so it sits apart from the others.
	addr, refused := translateSrc(t, `package p

// @ invariant C(c): c.n >= 0
type C struct{ n int }

func (c *C) Addr() { p := &c.n; *p = 1 }
`)
	if len(refused) > 0 || !strings.Contains(addr, "method C_Addr(c: Ref)\n  requires acc(c.C_n) && acc(c.C_n.ptr_Int)\n") {
		t.Errorf("Addr does not hold c.n whole (refused %v):\n%s", refused, addr)
	}
	for _, want := range []string{
		"requires acc(c.C_n, 1/2)\n  requires c.C_n >= 0\n  ensures acc(c.C_n, 1/2)\n  ensures c.C_n == old(c.C_n)\n",
		"method C_Val(c: C_v) returns (res0: Int)\n  requires c.C_v_n >= 0\n",
		"method C_Arg(x: Ref, c: Int) returns (res0: Bool)\n  requires acc(x.C_n, 1/2)\n  requires x.C_n >= 0\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

// TestTypeInvariantRefusals: every way an invariant cannot be placed, or
// placed honestly, is refused by name.
func TestTypeInvariantRefusals(t *testing.T) {
	cases := map[string]string{
		"Nope is not a struct type": `package p
// @ invariant Nope: x.n > 0
type Pot struct{ n int }
func (p *Pot) Add() { p.n = p.n + 1 }
`,
		"reads no field of Pot": `package p
// @ invariant Pot(p): 1 > 0
type Pot struct{ n int }
func (p *Pot) Add() { p.n = p.n + 1 }
`,
		"2 names select a field of T": `package p
type Cfg struct{ max int }
var cfg = Cfg{max: 1}
// @ invariant T: cfg.max >= r.max
type T struct{ max int }
func (r *T) Bump() { r.max = r.max + 1 }
`,
		"binder cfg names a package-level declaration": `package p
var cfg = &T{}
// @ invariant T(cfg): cfg.max >= 0
type T struct{ max int }
func (r *T) Bump() { r.max = r.max + 1 }
`,
		"package variable Led holds a T": `package p
// @ invariant T(r): r.n >= 0
type T struct{ n int }
var Led = &T{n: 1}
func (r *T) Get() int { return r.n }
`,
		"r.in.Ok, a field of a field": `package p
type In struct{ n int }
func (i In) Ok() bool { return i.n > 0 }
// @ invariant T(r): r.in.Ok()
type T struct{ in In }
func (r *T) Get() int { return r.in.n }
`,
		"a field of a field": `package p
type In struct{ n int }
// @ invariant T(r): r.in.n >= 0
type T struct{ in In }
func (r *T) Get() int { return r.in.n }
`,
		"exported field N": `package p
// @ invariant T(r): r.N >= 0
type T struct{ N int }
func (r *T) Get() int { return r.N }
`,
		"reads lim, which (*T).Hide declares": `package p
var lim = 5
// @ invariant T(r): r.n <= lim
type T struct{ n int }
func (r *T) Hide(lim int) int { return r.n }
`,
		"has no name to state it on": `package p
// @ invariant T(r): r.n >= 0
type T struct{ n int }
func (_ *T) Under() int { return 1 }
`,
		"no exported entry receives or returns a T": `package p
// @ invariant T(r): r.n >= 0
type T struct{ n int }
func (r *T) add() { r.n = r.n + 1 }
func Exported() int { return 1 }
`,
		"no exported function owes it": `// @ invariant count >= 0
package p
var count int
func bump() { count = count + 1 }
`,
		"Box.u holds a U": `package p
// @ invariant U(u): u.k >= 0
type U struct{ k int }
func (u *U) Get() int { return u.k }
type Box struct{ u *U }
var box Box
func BoxBreak() { if box.u != nil { box.u.k = -1 } }
`,
		"Reg.u holds a U": `package p
// @ invariant U(u): u.k >= 0
type U struct{ k int }
func (u *U) Get() int { return u.k }
type Reg struct{ u *U }
func (r *Reg) Break() { if r.u != nil { r.u.k = -1 } }
`,
		"the parameter xs of SlicePtrParam holds a U": `package p
// @ invariant U(u): u.k >= 0
type U struct{ k int }
func (u *U) Get() int { return u.k }
func SlicePtrParam(xs []*U) { if len(xs) > 0 { xs[0].k = -1 } }
`,
		"the parameter xs of SliceParam holds a U": `package p
// @ invariant U(u): u.k >= 0
type U struct{ k int }
func (u *U) Get() int { return u.k }
func SliceParam(xs []U) { if len(xs) > 0 { xs[0].k = -1 } }
`,
		"it reads lim, which SetLim writes": `package p
var lim = 10
// @ invariant L(r): r.k >= 0 && r.k <= lim
type L struct{ k int }
func (l *L) Get() int { return l.k }
func SetLim(n int) { setLim(n) }
func setLim(n int) { lim = n }
`,
		"it takes a variadic *U": `package p
// @ invariant U(u): u.k >= 0
type U struct{ k int }
func (u *U) Get() int { return u.k }
func Many(us ...*U) int { return len(us) }
`,
		"on one side of the contract only": `package p
// @ invariant T(r): r.n >= 0
type T struct{ n int }
// @ requires acc(r.n)
func (r *T) Get() int { return r.n }
`,
	}
	for want, src := range cases {
		_, refused := translateSrc(t, src)
		if all := strings.Join(refused, "\n"); !strings.Contains(all, want) {
			t.Errorf("no refusal %q in:\n%s", want, all)
		}
	}
}

// TestTypeInvariantNoFrameAcrossReentry: a call that may re-enter changes
// the field, so the tool claims no `old` frame there; a plain reader keeps it.
func TestTypeInvariantNoFrameAcrossReentry(t *testing.T) {
	got, refused := translateSrc(t, `package p

// @ invariant T(r): r.k >= 0
type T struct{ k int }

// @ requires r.k < 1000
func (r *T) Inc() { r.k = r.k + 1 }

func (r *T) Run(cb func()) bool { cb(); return true }

func (r *T) Get() int { return r.k }
`)
	if len(refused) > 0 {
		t.Fatalf("refused: %v", refused)
	}
	run := got[strings.Index(got, "method T_Run("):]
	run = run[:strings.Index(run, "{")]
	if strings.Contains(run, "old(") {
		t.Errorf("Run claims a frame across a re-entering call:\n%s", run)
	}
	if !strings.Contains(got, "ensures r.T_k == old(r.T_k)") {
		t.Errorf("Get lost its frame:\n%s", got)
	}
}

// TestTypeInvariantBasicFieldMethod: a method of a basic-typed field is a
// function of its value, so the invariant is accepted and placed.
func TestTypeInvariantBasicFieldMethod(t *testing.T) {
	src := `package p
type Addr string
// @ pure
func (a Addr) Ok() bool { return a != "" }
// @ invariant T(r): r.a == "" || r.a.Ok()
type T struct{ a Addr }
// @ requires owns(r.a)
// @ ensures  owns(r.a)
func (r *T) Set(a Addr) { if a.Ok() { r.a = a } }
`
	got, refused := translateSrc(t, src)
	if len(refused) > 0 {
		t.Fatalf("refused: %v", refused)
	}
	if !strings.Contains(got, "ensures r.T_a == Seq[Int]() || Addr_Ok(r.T_a)") {
		t.Errorf("the invariant is not owed:\n%s", got)
	}
}
