package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func methodBlock(vpr, name string) string {
	start := strings.Index(vpr, "method "+name+"(")
	if start < 0 {
		return ""
	}
	if end := strings.Index(vpr[start:], "\n}\n"); end >= 0 {
		return vpr[start : start+end]
	}
	return vpr[start:]
}

// dropFuncs removes whole top-level functions from src, for the bare RED.
func dropFuncs(src string, names ...string) string {
	lines := strings.Split(src, "\n")
	var out []string
	drop := false
	for _, ln := range lines {
		if !drop {
			for _, n := range names {
				if strings.HasPrefix(ln, "func "+n+"(") {
					drop = true
					break
				}
			}
			if !drop {
				out = append(out, ln)
			}
			continue
		}
		if ln == "}" {
			drop = false
		}
	}
	return strings.Join(out, "\n")
}

// T190 fix: a clause call to a foreign method becomes a generated spec only
// when the method is a function of values alone; a heap read is refused.
// A body call to a declared name is still opaque and forgets what it may
// write, and a heap-reading body call is never a dropped pure term.
func TestUseImportsGnoSpec(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	const fixture = "testdata/usegnospec.gno"
	src, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{fixture}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	refused := tr.refusals()
	if len(refused) != 2 {
		t.Fatalf("refusals = %v, want the two heap-reading clause calls", refused)
	}
	for _, r := range refused {
		if !strings.Contains(r, "reads heap through its receiver") ||
			!(strings.Contains(r, "tok.ID") || strings.Contains(r, "t.Get")) {
			t.Errorf("unclear refusal: %q", r)
		}
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Errorf("self check: %v", faults)
	}
	// A value receiver its package declares `// @ pure` is a pure term.
	for _, want := range []string{
		"function valueonly_ID_String(",
		"field addrset_ReadonlySet_set:",
		"Pair_v_mk(0, Seq[Int]())",
		"Pair_v_mk(1, Seq[Int]())",
	} {
		if !strings.Contains(vpr, want) {
			t.Errorf("the generated spec did not declare %q", want)
		}
	}
	// A reference receiver must not be a pure function of the reference.
	for _, bad := range []string{"function grc721_Token_ID(", "function avl_Tree_Get("} {
		if strings.Contains(vpr, bad) {
			t.Errorf("a heap-reading method was emitted as a pure function: %s", bad)
		}
	}
	// A body call to the clause-declared name is a call, not a pure term.
	nb := methodBlock(vpr, "nameBody")
	if nb == "" {
		t.Fatal("no nameBody method")
	}
	if strings.Contains(nb, "res0 := grc721_TokenID_String(tid)") {
		t.Errorf("body call emitted as a pure term:\n%s", nb)
	}
	if !strings.Contains(nb, "tmp") || !strings.Contains(nb, "slot_reentry()") {
		t.Errorf("body call is not opaque:\n%s", nb)
	}
	// The call forgets the receiver's field the body holds: the value fact
	// goes with the permission.
	ih := methodBlock(vpr, "idHeld")
	if ih == "" {
		t.Fatal("no idHeld method")
	}
	for _, want := range []string{
		"exhale acc(tok.grc721_Token_id",
		"inhale acc(tok.grc721_Token_id",
	} {
		if !strings.Contains(ih, want) {
			t.Errorf("the body call did not forget tok.id: missing %q\n%s", want, ih)
		}
	}

	// The PREMISES line names the author's declaration, not an inference.
	if p := strings.Join(tr.premises, "\n"); !strings.Contains(p,
		"valueonly_ID_String: declared pure by the author's `// @ pure` / `assume pure func` contract") ||
		!strings.Contains(p, "on valueonly_ID.String") {
		t.Errorf("the declared-pure premise is missing or wrong: %q", p)
	}

	// The RED the fix answers: without the `use` lines nothing declares the
	// clause's calls, so the file is refused by its own structural check.
	bare := dropFuncs(strings.ReplaceAll(string(src), "// @ use \"gno.land/", "// @ unused \"gno.land/"),
		"nameBody", "idBody", "idHeld")
	dir := t.TempDir()
	path := filepath.Join(dir, "bare.gno")
	if err := os.WriteFile(path, []byte(bare), 0o644); err != nil {
		t.Fatal(err)
	}
	bareVpr, _, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate bare: %v", err)
	}
	faults := strings.Join(selfCheck(bareVpr), "\n")
	if !strings.Contains(faults, "grc721_Token_ID") || !strings.Contains(faults, "String") {
		t.Errorf("without `use` the file should call undeclared names, got: %q", faults)
	}
}

// gnoFixtureDir is a scratch directory whose `p` is the fixture packages, so
// a witness fixture resolves gno.land/p/x/... imports.
func gnoFixtureDir(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs("testdata/p")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(abs, filepath.Join(dir, "p")); err != nil {
		t.Fatal(err)
	}
	return dir
}

// gnoFixture writes a witness into a fixture dir and translates it.
func gnoFixture(t *testing.T, dir, src string) (string, *translator) {
	t.Helper()
	path := filepath.Join(dir, "witness.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	return vpr, tr
}

// T190 fix 3: purity is never inferred from a signature. ra.Read() returns
// rb.ReadN(): a value-only signature, but no pure contract. VM: rb.N is 0 and
// ra.Read() is 0 at entry; rb.Bump() sets N=1, so ra.Read() is 1 at exit. The
// inferred term froze 0 and "proved" the false ensures, so it must refuse.
func TestGnoSpecRefusesUndeclaredCrossPackageRead(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import (
	"gno.land/p/x/ra"
	"gno.land/p/x/rb"
)

// @ use "gno.land/p/x/ra"

// @ requires ra.Read() == 0
// @ ensures  ra.Read() == 0
func witness() int {
	rb.Bump()
	return 1
}
`
	vpr, tr := gnoFixture(t, dir, src)
	refused := strings.Join(tr.refusals(), "\n")
	if !strings.Contains(refused, "ra.Read") || !strings.Contains(refused, "explicit pure contract") {
		t.Fatalf("the cross-package clause call did not refuse for want of a pure contract: %v", tr.refusals())
	}
	if strings.Contains(vpr, "function ra_Read(") {
		t.Errorf("a function with no pure contract became a pure term:\n%s", vpr)
	}
	if p := strings.Join(tr.premises, "\n"); strings.Contains(p, "ra_Read") {
		t.Errorf("an undeclared function is claimed pure: %q", p)
	}
}

// T190 fix 3: the same refusal for a same-package global read. ReadPlus reads
// N and Bump sets N++, so the exit value (1) differs from the frozen entry
// value (0); without an explicit pure contract the clause must refuse.
func TestGnoSpecRefusesUndeclaredOwnGlobalRead(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import "gno.land/p/x/globalread"

// @ use "gno.land/p/x/globalread"

// @ requires globalread.ReadPlus(0) == 0
// @ ensures  globalread.ReadPlus(0) == 0
func witness() int {
	globalread.Bump()
	return 1
}
`
	vpr, tr := gnoFixture(t, dir, src)
	refused := strings.Join(tr.refusals(), "\n")
	if !strings.Contains(refused, "globalread.ReadPlus") ||
		!strings.Contains(refused, "explicit pure contract") {
		t.Fatalf("the same-package clause call did not refuse for want of a pure contract: %v", tr.refusals())
	}
	if strings.Contains(vpr, "function globalread_ReadPlus(") {
		t.Errorf("a function reading a package global became a pure term:\n%s", vpr)
	}
	if p := strings.Join(tr.premises, "\n"); strings.Contains(p, "globalread_ReadPlus") {
		t.Errorf("a global-reading function is claimed pure: %q", p)
	}
}

// T190 fix 3: the same value-only shape with no pure declaration must refuse.
// valueplain.ID.String matches valueonly.ID.String, but only the latter says
// `// @ pure`.
func TestGnoSpecRefusesUndeclaredValueOnlyMethod(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import "gno.land/p/x/valueplain"

// @ use "gno.land/p/x/valueplain"

func name(id valueplain.ID) string {
	return string(id)
}

// @ ensures result == id.String()
func claim(id valueplain.ID) string {
	return string(id)
}
`
	vpr, tr := gnoFixture(t, dir, src)
	refused := strings.Join(tr.refusals(), "\n")
	if !strings.Contains(refused, "id.String") ||
		!strings.Contains(refused, "explicit pure contract") {
		t.Fatalf("a value-only method with no pure contract was not refused: %v", tr.refusals())
	}
	if strings.Contains(vpr, "function valueplain_ID_String(") {
		t.Errorf("a value-only method with no pure contract became a pure term:\n%s", vpr)
	}
}

// T190 fix 3: an `assume pure func` in the package's own ghost block is an
// explicit contract, so it still earns a generated spec and a claim that is
// true by the term's definition.
func TestGnoSpecAcceptsAssumedPure(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import "gno.land/p/x/pureassume"

// @ use "gno.land/p/x/pureassume"

// @ ensures result == pureassume.Twice(n)
func claim(n int) int {
	return pureassume.Twice(n)
}
`
	vpr, tr := gnoFixture(t, dir, src)
	if refused := tr.refusals(); len(refused) != 0 {
		t.Fatalf("an explicit `assume pure func` was refused: %v", refused)
	}
	if !strings.Contains(vpr, "function pureassume_Twice(") {
		t.Errorf("the explicit pure contract did not generate a spec:\n%s", vpr)
	}
	if p := strings.Join(tr.premises, "\n"); !strings.Contains(p, "pureassume_Twice: declared pure by the author's") ||
		!strings.Contains(p, "on pureassume.Twice") {
		t.Errorf("the explicit pure read is not reported as a premise: %q", p)
	}
	if c := methodBlock(vpr, "claim"); !strings.Contains(c, "tmp") {
		t.Errorf("the body call is not opaque:\n%s", c)
	}
}

// T190 fix 4: a qualified `assume pure func strconv.Itoa` in badqualified's
// own ghost block names ANOTHER package's function, so it must not bless the
// local Itoa. VM: N=0 and Itoa(0)="0" at entry; Bump sets N=1, so Itoa(0)
// is "1" at exit and the frozen entry term proves a false `ensures`.
func TestGnoSpecRefusesQualifiedDeclOnLocalName(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import "gno.land/p/x/badqualified"

// @ use "gno.land/p/x/badqualified"

// @ requires badqualified.Itoa(0) == "0"
// @ ensures  badqualified.Itoa(0) == "0"
func witness() int {
	badqualified.Bump()
	return 1
}
`
	vpr, tr := gnoFixture(t, dir, src)
	refused := strings.Join(tr.refusals(), "\n")
	if !strings.Contains(refused, "badqualified.Itoa") || !strings.Contains(refused, "explicit pure contract") {
		t.Fatalf("a qualified declaration blessed a same-named local function: %v", tr.refusals())
	}
	if strings.Contains(vpr, "function badqualified_Itoa(") {
		t.Errorf("a qualified declaration blessed a same-named local function:\n%s", vpr)
	}
	if p := strings.Join(tr.premises, "\n"); strings.Contains(p, "badqualified_Itoa") {
		t.Errorf("a mismatched declaration is claimed pure: %q", p)
	}
}

// T190 fix 4: a declaration of a different arity must not bless the function.
// VM: N=0 and Twice(0)=0 at entry; Bump sets N=1, so Twice(0)=1 at exit and
// the frozen entry term proves the false `ensures`.
func TestGnoSpecRefusesMismatchedDeclArity(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import "gno.land/p/x/badarity"

// @ use "gno.land/p/x/badarity"

// @ requires badarity.Twice(0) == 0
// @ ensures  badarity.Twice(0) == 0
func witness() int {
	badarity.Bump()
	return 1
}
`
	vpr, tr := gnoFixture(t, dir, src)
	refused := strings.Join(tr.refusals(), "\n")
	if !strings.Contains(refused, "badarity.Twice") || !strings.Contains(refused, "explicit pure contract") {
		t.Fatalf("a different-arity declaration blessed the function: %v", tr.refusals())
	}
	if strings.Contains(vpr, "function badarity_Twice(") {
		t.Errorf("a different-arity declaration blessed the function:\n%s", vpr)
	}
}

// T190 fix 4: the same arity is not enough; a parameter or result type that
// differs must refuse. VM: N=0 at entry, Bump makes it 1, so both functions
// move 0 -> 1 while the frozen term would stay 0.
func TestGnoSpecRefusesMismatchedDeclTypes(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	for _, fn := range []string{"Twice", "Thrice"} {
		src := `package witness

import "gno.land/p/x/badtypes"

// @ use "gno.land/p/x/badtypes"

// @ requires badtypes.` + fn + `(0) == 0
// @ ensures  badtypes.` + fn + `(0) == 0
func witness() int {
	badtypes.Bump()
	return 1
}
`
		vpr, tr := gnoFixture(t, dir, src)
		refused := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refused, "badtypes."+fn) || !strings.Contains(refused, "explicit pure contract") {
			t.Fatalf("%s: a declaration of the wrong type blessed the function: %v", fn, tr.refusals())
		}
		if strings.Contains(vpr, "function badtypes_"+fn+"(") {
			t.Errorf("%s: a declaration of the wrong type blessed the function:\n%s", fn, vpr)
		}
	}
}

// T190 fix 4: a declaration correctly qualified by the function's own package,
// with its real signature, still declares it pure. VM: Twice(3) is 6 both at
// entry and at exit, so the claim is true.
func TestGnoSpecAcceptsSelfQualifiedDecl(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import "gno.land/p/x/selfqualified"

// @ use "gno.land/p/x/selfqualified"

// @ ensures result == selfqualified.Twice(n)
func claim(n int) int {
	return selfqualified.Twice(n)
}
`
	vpr, tr := gnoFixture(t, dir, src)
	if refused := tr.refusals(); len(refused) != 0 {
		t.Fatalf("a correctly self-qualified declaration was refused: %v", refused)
	}
	if !strings.Contains(vpr, "function selfqualified_Twice(") {
		t.Errorf("the correctly qualified declaration did not generate a spec:\n%s", vpr)
	}
	if p := strings.Join(tr.premises, "\n"); !strings.Contains(p, "selfqualified_Twice: declared pure by the author's") ||
		!strings.Contains(p, "on selfqualified.Twice") {
		t.Errorf("the qualified declaration is not named on PREMISES: %q", p)
	}
}

// --- re-exam attacks (uncommitted) ---

// reexamDir is a scratch root whose p/ holds the given foreign packages.
func reexamDir(t *testing.T, pkgs map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for path, src := range pkgs {
		d := filepath.Join(dir, "p", path)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, filepath.Base(path)+".gno"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func reexamLog(t *testing.T, vpr string, tr *translator, needles ...string) {
	t.Helper()
	t.Logf("refusals: %v", tr.refusals())
	t.Logf("premises: %v", tr.premises)
	for _, ln := range strings.Split(vpr, "\n") {
		for _, n := range needles {
			if strings.Contains(ln, n) {
				t.Logf("vpr: %s", ln)
				break
			}
		}
	}
}

// A local pure function spelled like the foreign one's Viper name must not
// stand in for the foreign call. VM: ReadPlus(0) is 1 at exit after Bump.
func TestReexamLocalPureNameCollidesImportedFunc(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import "gno.land/p/x/globalread"

// @ use "gno.land/p/x/globalread"

// @ pure
func globalread_ReadPlus(k int) int { return k + 1 }

// @ ensures result == globalread.ReadPlus(0)
func witness() int {
	return 1
}
`
	vpr, tr := gnoFixture(t, dir, src)
	reexamLog(t, vpr, tr, "globalread_ReadPlus", "ReadPlus")
	if len(tr.refusals()) == 0 && strings.Contains(vpr, "globalread_ReadPlus(0)") {
		t.Errorf("UNSOUND: the foreign clause call resolved to a local pure function")
	}
}

// The same collision on a method: local type valueplain with method
// ID_String vs foreign valueplain.ID.String. VM: id.String() == string(id).
func TestReexamLocalPureNameCollidesMethod(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import vp "gno.land/p/x/valueplain"

// @ use "gno.land/p/x/valueplain"

type valueplain string

// @ pure
func (v valueplain) ID_String() string { return "x" }

// @ ensures result == id.String()
func claim(id vp.ID) string {
	return "x"
}
`
	vpr, tr := gnoFixture(t, dir, src)
	reexamLog(t, vpr, tr, "ID_String", "claim")
	if len(tr.refusals()) == 0 {
		t.Errorf("UNSOUND?: no refusal for a method with no pure contract")
	}
}

// A body call translated BEFORE any clause declares the name, then a clause.
func TestReexamBodyCallBeforeClause(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import "gno.land/p/x/valueonly"

// @ use "gno.land/p/x/valueonly"

func first(id valueonly.ID) string {
	return id.String()
}

// @ ensures result == id.String()
func second(id valueonly.ID) string {
	return string(id)
}
`
	vpr, tr := gnoFixture(t, dir, src)
	reexamLog(t, vpr, tr, "valueonly_ID_String")
	if f := selfCheck(vpr); len(f) > 0 {
		t.Errorf("self check: %v", f)
	}
	t.Logf("first:\n%s", methodBlock(vpr, "first"))
}

// Value-typed struct and array arguments: if the encoding is a Ref, a pure
// term of it is frozen across a write through an alias. VM: the second
// assert is false (Get(q) == 1, First(a) == 1).
func TestReexamBoxedValueArgs(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := reexamDir(t, map[string]string{"gno.land/p/y/vstruct": `package vstruct

type P struct{ A int }

// @ pure
func Get(p P) int { return p.A }

// @ pure
func (p P) Val() int { return p.A }

// @ pure
func First(a [2]int) int { return a[0] }
`})
	src := `package witness

import "gno.land/p/y/vstruct"

// @ use "gno.land/p/y/vstruct"

func boxS() int {
	q := vstruct.P{}
	pq := &q
	// @ assert vstruct.Get(q) == 0 && q.Val() == 0
	pq.A = 1
	// @ assert vstruct.Get(q) == 0 && q.Val() == 0
	return q.A
}

func boxA() int {
	var a [2]int
	pa := &a
	// @ assert vstruct.First(a) == 0
	pa[0] = 1
	// @ assert vstruct.First(a) == 0
	return a[0]
}
`
	vpr, tr := gnoFixture(t, dir, src)
	reexamLog(t, vpr, tr, "vstruct_", "function ")
	t.Logf("selfcheck: %v", selfCheck(vpr))
	t.Logf("boxS:\n%s", methodBlock(vpr, "boxS"))
	t.Logf("boxA:\n%s", methodBlock(vpr, "boxA"))
	for _, ln := range strings.Split(vpr, "\n") {
		if strings.HasPrefix(ln, "function vstruct_") && strings.Contains(ln, ": Ref") {
			t.Errorf("UNSOUND?: value function over a reference: %s", ln)
		}
	}
}

// A promoted method through an embedded foreign value: the term must take
// the embedded field, not the outer struct.
func TestReexamPromotedMethod(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import "gno.land/p/x/valueonly"

// @ use "gno.land/p/x/valueonly"

type W struct {
	valueonly.ID
	N int
}

// @ ensures result == w.String()
func claim(w W) string {
	return string(w.ID)
}
`
	vpr, tr := gnoFixture(t, dir, src)
	reexamLog(t, vpr, tr, "valueonly_ID_String")
	if f := selfCheck(vpr); len(f) > 0 {
		t.Errorf("self check: %v", f)
	}
}

// The clash without `use`: the gate must not depend on the generated spec.
func TestFixLocalPureNameCollidesWithoutUse(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import "gno.land/p/x/globalread"

// @ pure
func globalread_ReadPlus(k int) int { return k + 1 }

// @ ensures result == globalread.ReadPlus(0)
func witness() int {
	return 1
}
`
	vpr, tr := gnoFixture(t, dir, src)
	reexamLog(t, vpr, tr, "globalread_ReadPlus")
	if strings.Contains(vpr, "ensures res0 == globalread_ReadPlus(0)") {
		t.Errorf("UNSOUND: the foreign clause call resolved to a local pure function")
	}
}

// The clash through a body call: globalread.ReadPlus(0) must not be the
// local pure term, or `ensures result == 1` proves for a body returning 0.
func TestFixLocalPureNameCollidesBodyCall(t *testing.T) {
	t.Setenv("GNOROOT", gnoRoot("."))
	dir := gnoFixtureDir(t)
	src := `package witness

import "gno.land/p/x/globalread"

// @ pure
func globalread_ReadPlus(k int) int { return k + 1 }

// @ ensures result == 1
func witness() int {
	return globalread.ReadPlus(0)
}
`
	vpr, tr := gnoFixture(t, dir, src)
	reexamLog(t, vpr, tr, "globalread_ReadPlus")
	if strings.Contains(methodBlock(vpr, "witness"), "res0 := globalread_ReadPlus(0)") {
		t.Errorf("UNSOUND: the foreign body call resolved to a local pure function")
	}
	// Declared after the call: Viper ignores order, so the call would still
	// read the local body.
	src2 := strings.Replace(src, "// @ pure\nfunc globalread_ReadPlus(k int) int { return k + 1 }\n", "", 1) +
		"\n// @ pure\nfunc globalread_ReadPlus(k int) int { return k + 1 }\n"
	vpr2, tr2 := gnoFixture(t, dir, src2)
	reexamLog(t, vpr2, tr2, "globalread_ReadPlus")
	if len(tr2.refusals()) == 0 {
		t.Errorf("UNSOUND: a later local pure function stands in for the foreign body call")
	}
}
