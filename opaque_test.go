package main

import (
	"os/exec"
	"path/filepath"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// opaqueFixture parses one fixture file into its translator and functions.
func opaqueFixture(t *testing.T, path string) (*translator, map[string]*gnolang.FuncDecl) {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	af, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	fn := gnolang.Go2Gno(fset, af, af.Comments).(*gnolang.FileNode)
	tr := newTranslator(string(src), checkTypes(path, src))
	fds := map[string]*gnolang.FuncDecl{}
	for _, d := range fn.Decls {
		if fd, ok := d.(*gnolang.FuncDecl); ok {
			fds[string(fd.Name)] = fd
		}
	}
	return tr, fds
}

// varsNamed lists the variables called name declared under s, by position.
func varsNamed(s *types.Scope, name string) []types.Object {
	var out []types.Object
	var walk func(*types.Scope)
	walk = func(s *types.Scope) {
		if o, ok := s.Lookup(name).(*types.Var); ok {
			out = append(out, o)
		}
		for c := range s.Children() {
			walk(c)
		}
	}
	walk(s)
	sort.Slice(out, func(i, j int) bool { return out[i].Pos() < out[j].Pos() })
	return out
}

// TestPrivateLocals: one function per line of the private-local rule (A1–A3);
// nth picks among several variables of the same name, by position.
func TestPrivateLocals(t *testing.T) {
	tr, fds := opaqueFixture(t, "testdata/opaque/private.gno")
	rows := []struct {
		fn, v string
		nth   int
		want  bool
	}{
		{"privRef", "p", 0, true},
		{"privNew", "p", 0, true},
		{"privVar", "p", 0, true},
		{"privLit", "p", 0, true},
		{"privNil", "p", 0, true},
		{"privScalarArray", "p", 0, true},
		{"privScalarArray", "q", 0, false}, // q := p.Arr is no allocation form
		{"privStructValueField", "p", 0, true},
		{"privBasic", "x", 0, true},
		{"privBasicVar", "n", 0, true},
		{"privBasicVar", "i", 0, true},
		{"privShadow", "p", 0, true},
		{"privShadow", "p", 1, false},
		{"npArg", "p", 0, false},
		{"npRecv", "p", 0, false},
		{"npAssign", "p", 0, false},
		{"npStore", "p", 0, false},
		{"npStoreField", "p", 0, false},
		{"npStoreSlice", "p", 0, false},
		{"npStoreLit", "p", 0, false},
		{"npReturn", "p", 0, false},
		{"npCapture", "p", 0, false},
		{"npAddr", "p", 0, false},
		{"npAddrField", "p", 0, false},
		{"npAddrElem", "p", 0, false},
		{"npPtrMethodOnValueField", "p", 0, false},
		{"npMethodValue", "p", 0, false},
		{"npFieldMethodValue", "p", 0, false},
		{"npSliceArrayField", "p", 0, false},
		{"npRangeField", "p", 0, false},
		{"npRangeField", "n", 0, true},
		{"npDeref", "p", 0, false},
		{"npDerefWrite", "p", 0, false},
		{"npDeepPath", "p", 0, false},
		{"npIndexPath", "p", 0, false},
		{"npRefField", "p", 0, false},
		{"npRefFieldIn", "p", 0, false},
		{"npSliceField", "p", 0, false},
		{"npComparePtr", "p", 0, false},
		{"npReassign", "p", 0, false},
		{"npConvert", "p", 0, false},
		{"npNotAlloc", "p", 0, false},
		{"npBasicAddr", "x", 0, false},
		{"npBasicCapture", "x", 0, false},
		{"npLitOnlyReads", "p", 0, false},
		{"npParam", "p", 0, false},
		{"npInterfaceField", "p", 0, false},
		{"npFuncField", "p", 0, false},
		{"npTypeAssert", "p", 0, false},
	}
	for _, r := range rows {
		fd := fds[r.fn]
		if fd == nil {
			t.Fatalf("%s: no such function", r.fn)
		}
		fs := tr.scopeOf(fd)
		if fs == nil {
			t.Fatalf("%s: function scope not matched", r.fn)
		}
		vs := varsNamed(fs.scope, r.v)
		if r.nth >= len(vs) {
			t.Fatalf("%s: no %s #%d", r.fn, r.v, r.nth)
		}
		priv := tr.privateLocals(fd)
		if got := priv[vs[r.nth]]; got != r.want {
			t.Errorf("%s: %s #%d private=%v, want %v", r.fn, r.v, r.nth, got, r.want)
		}
	}
	// Line directives move Gno spans off the raw offsets the scopes use:
	// sink = p is read at a fake spot. A file with one has no private local.
	tr, fds = opaqueFixture(t, "testdata/opaque/linedir.gno")
	for _, r := range []struct{ fn, v string }{
		{"lineDir", "p"},
		{"inlineDir", "p"},
		{"privElsewhere", "q"}, // private but for the directives elsewhere
	} {
		fs := tr.scopeOf(fds[r.fn])
		if fs == nil {
			t.Fatalf("%s: function scope not matched", r.fn)
		}
		vs := varsNamed(fs.scope, r.v)
		if len(vs) == 0 || tr.privateLocals(fds[r.fn])[vs[0]] {
			t.Errorf("%s: %s private in a file with line directives", r.fn, r.v)
		}
	}
}

// TestStrictReach: every case where reachOf answers nothing, silently or by
// an error, is ok=false with its reason; the rest start at the cell itself.
func TestStrictReach(t *testing.T) {
	tr, _ := opaqueFixture(t, "testdata/opaque/strict.gno")
	pkg := tr.ti.pkg
	local := func(n string) types.Type { return pkg.Scope().Lookup(n).Type() }
	foreign := types.NewPackage("gno.land/p/demo/lib", "lib")
	named := func(p *types.Package, n string, u types.Type) *types.Named {
		return types.NewNamed(types.NewTypeName(0, p, n, nil), u, nil)
	}
	fIface := named(foreign, "Fire", types.NewInterfaceType(nil, nil).Complete())
	realm := named(types.NewPackage(gnoBuiltinsPkg, "gnobuiltins"), "realm", types.NewStruct(nil, nil))
	tree := named(foreign, "Tree", types.NewStruct([]*types.Var{types.NewField(0, foreign, "n", types.Typ[types.Int], false)}, nil))
	tr.tinv.objModels = append(tr.tinv.objModels, &objModel{base: "Tree", pkg: foreign, typ: tree, opaque: true})
	tr.heapArray["HA_Buf"] = 4 // a heap array field: adtFor gives no ADT
	chInt := types.NewChan(types.SendRecv, types.Typ[types.Int])
	emptyAny := types.NewInterfaceType(nil, nil).Complete()
	bad := []struct {
		name string
		typ  types.Type
		why  string
	}{
		{"foreign named interface", fIface, "reach the model cannot bound"},
		{"pointer to foreign interface field", types.NewPointer(types.NewStruct([]*types.Var{types.NewField(0, pkg, "I", fIface, false)}, nil)), "reach the model cannot bound"},
		{"foreign object model", types.NewPointer(tree), "foreign object model"},
		{"map with unknown element", types.NewMap(types.Typ[types.Int], chInt), "element field is unknown"},
		{"struct not modelled", local("HA"), "not modelled"},
		{"pointer to struct not modelled", types.NewPointer(local("HA")), "not modelled"},
		{"pointer to empty struct", types.NewPointer(types.NewStruct(nil, nil)), "cannot bound"},
		{"unknown any", emptyAny, "reach the model cannot bound"},
		{"channel", chInt, "reach the model cannot bound"},
		{"nil type", nil, "unresolved"},
	}
	for _, r := range bad {
		n := len(tr.errs)
		locs, ok := tr.strictReach("x", r.typ)
		if ok || len(locs) != 1 || !strings.Contains(locs[0], r.why) {
			t.Errorf("%s: ok=%v %q, want ok=false with %q", r.name, ok, locs, r.why)
		}
		if len(tr.errs) != n {
			t.Errorf("%s: strictReach left an error: %q", r.name, tr.errs[n:])
		}
	}
	good := []struct {
		name string
		typ  types.Type
		has  string
	}{
		{"int", types.Typ[types.Int], ""},
		{"builtin realm token", realm, ""},
		{"pointer to struct", types.NewPointer(local("T")), "x."},
		{"slice", types.NewSlice(types.Typ[types.Int]), "x"},
		{"map", types.NewMap(types.Typ[types.Int], types.Typ[types.Int]), "x."},
		{"array of pointers", types.NewArray(types.NewPointer(local("T2")), 2), "x[1]"},
		{"struct value with references", local("V"), "x."},
		{"local interface with no implementer", local("Local"), ""},
		{"empty struct", types.NewStruct(nil, nil), ""},
		{"map to empty struct", types.NewMap(types.Typ[types.String], types.NewStruct(nil, nil)), "x."},
		{"function value", local("WithFn").Underlying().(*types.Struct).Field(0).Type(), envMarker + "x"},
		{"struct with a function field", types.NewPointer(local("WithFn")), envMarker + "x"},
	}
	if locs, ok := tr.strictReach("x", realm); !ok || len(locs) != 1 {
		t.Errorf("builtin realm: ok=%v %q, want ok and no cells", ok, locs)
	}
	// T246: a self-referring type is accepted and its fields forget type-wide.
	tr.widePending = nil
	if locs, ok := tr.strictReach("x", types.NewPointer(local("Node"))); !ok || !tr.widePending["Node_Next"] {
		t.Errorf("self-referring: ok=%v %q wide=%v, want ok and Node_Next wide", ok, locs, tr.widePending)
	}
	for _, r := range good {
		locs, ok := tr.strictReach("x", r.typ)
		if !ok || len(locs) == 0 || locs[0] != "x" {
			t.Errorf("%s: ok=%v %q, want ok and x first", r.name, ok, locs)
			continue
		}
		if r.has != "" && !slices.ContainsFunc(locs[1:], func(l string) bool { return strings.Contains(l, r.has) }) {
			t.Errorf("%s: reach %q has no %q", r.name, locs, r.has)
		}
	}
}

// TestOpaqueReach: each call kind (a)-(e) directly, through one and two own
// callees, a method, recursion and a literal; and functions that reach none.
func TestOpaqueReach(t *testing.T) {
	path := "testdata/opaque/reach/a.gno"
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	af, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	fn := gnolang.Go2Gno(fset, af, af.Comments).(*gnolang.FileNode)
	got := tr.opaqueReach([]*gnolang.FileNode{fn}, []*typeIndex{checkTypes(path, src)})
	rows := []struct {
		fn, why string // why "" means: not in the set
	}{
		{"kindA", "olib.Fire (contract-less)"},
		{"kindB", "sib (a sibling stub)"},
		{"kindC", "f (a function value)"},
		{"kindD", "i.M (an interface method)"},
		{"kindE", "refusedFn (refused)"},
		{"via1", "calls kindA, which calls olib.Fire"},
		{"via2", "calls via1, which calls kindA, which"},
		{"S_Fire", "calls kindB, which"},
		{"viaMethod", "calls S_Fire, which"},
		{"recB", "kindC"},
		{"recA", "calls recB, which"},
		{"viaLit", "calls lit@a.gno:"},
		{"selfRec", ""},
		{"pure", ""},
		{"callsPure", ""},
		{"libOnly", ""},
		{"refusedFn", ""},
	}
	for _, r := range rows {
		why, in := got[r.fn]
		switch {
		case r.why == "" && in:
			t.Errorf("%s: in opaqueReach (%s), want out", r.fn, why)
		case r.why != "" && !strings.Contains(why, r.why):
			t.Errorf("%s: reason %q, want %q", r.fn, why, r.why)
		}
	}
	for m := range got {
		if !slices.ContainsFunc(rows, func(r struct{ fn, why string }) bool { return r.fn == m }) && !strings.HasPrefix(m, "lit@") {
			t.Errorf("%s: in opaqueReach (%s), not expected", m, got[m])
		}
	}
}

// TestOpaqueReachFinalPass: an own callee in opaqueReach (P3's fire) is an
// opaque call in the emitted Viper, not only in the pass that computes it.
func TestOpaqueReachFinalPass(t *testing.T) {
	got, _, err := translatePackage([]string{"testdata/opq/p3.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(got, "\n  fire()\n")
	if !ok || !strings.HasPrefix(after, "  slot_reentry()\n") ||
		!strings.Contains(after[:strings.Index(after, "res0 :=")], "only private locals keep their facts") {
		t.Errorf("fire() is not forgotten after:\n%s", got)
	}
}

// wantOpaqueRefusal: some refusal is the opaque-call forget's, naming why.
func wantOpaqueRefusal(t *testing.T, errs []string, why string) {
	t.Helper()
	for _, e := range errs {
		if strings.Contains(e, "an opaque call may write through") && strings.Contains(e, why) {
			return
		}
	}
	t.Errorf("want an opaque-call refusal naming %q, got %v", why, errs)
}

// rxProve (re-exam T256): writes files into a temp package beside a `p`
// link to testdata/p, translates entry, and runs the backend if asked.
func rxProve(t *testing.T, files map[string]string, entry string, backendToo bool) (string, []string, string) {
	t.Helper()
	dir := t.TempDir()
	abs, _ := filepath.Abs("testdata/p")
	if err := os.Symlink(abs, filepath.Join(dir, "p")); err != nil {
		t.Fatal(err)
	}
	for n, s := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	vpr, tr, err := translatePackage([]string{filepath.Join(dir, entry)}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	refs := tr.refusals()
	text := ""
	if backendToo && strings.Contains(vpr, "method ") {
		requireProver(t)
		if exec.Command("docker", "image", "inspect", image).Run() != nil {
			t.Skip("no docker image")
		}
		t.Setenv("GNOPROVE_CACHE", t.TempDir())
		vp := filepath.Join(dir, "out.vpr")
		os.WriteFile(vp, []byte(vpr), 0o644)
		text = backendRun(vp, "").text
	}
	return vpr, refs, text
}

// TestRxT256Probes: new shapes; every claim below is false in the VM, so a
// run that refuses nothing and prints "successfully" is a wrong proof.
func TestRxT256Probes(t *testing.T) {
	sib := func(a, b string) map[string]string { return map[string]string{"a.gno": a, "b.gno": b} }
	one := func(a string) map[string]string { return map[string]string{"a.gno": a} }
	cases := []struct {
		name  string
		files map[string]string
	}{
		// C refused only in the final pass, with a false contract; B trusts it. VM: g.X == 7.
		{"fprContract", one(`package q
import "x/lib"
var g = &lib.T{X: 1}
func A() { lib.Fire() }
// @ requires acc(g.X)
// @ ensures acc(g.X) && g.X == 1
func C() { q := &lib.C1{}; A(); _ = q; g.X = 7 }
// @ requires acc(g.X) && g.X == 1
// @ ensures acc(g.X) && g.X == 1
func B() { C() }
`)},
		// Same, C refused in the first pass too (defer in a loop). VM: g.X == 7.
		{"firstContract", one(`package q
import "x/lib"
var g = &lib.T{X: 1}
// @ requires acc(g.X)
// @ ensures acc(g.X) && g.X == 1
func C() { for i := 0; i < 1; i++ { defer lib.Nop() }; g.X = 7 }
// @ requires acc(g.X) && g.X == 1
// @ ensures acc(g.X) && g.X == 1
func B() { C() }
`)},
		// final-pass-only refused C writes an int global B's contract does not name; B's result reads it. VM: 7.
		{"fprUnnamedGlobal", one(`package q
import "x/lib"
var n int
func A() { lib.Fire() }
func C() { q := &lib.C1{}; A(); _ = q; n = 7 }
// @ ensures res0 == 0
func B() int { n = 0; C(); return n }
`)},
		// contract-less sibling writes an int global. VM: n == 5.
		{"sibInt", sib(`package q
var n int
// @ requires n == 0
// @ ensures n == 0
func F() { bump() }
`, `package q
func bump() { n = 5 }
`)},
		// sibling keeps a pointer then writes through it. VM: 7.
		{"sibKept", sib(`package q
type T struct{ X int }
// @ ensures acc(res0.X) && res0.X == 1
func F() *T { p := &T{}; keep(p); p.X = 1; fire(); return p }
`, `package q
var kept *T
func keep(p *T) { kept = p }
func fire() { if kept != nil { kept.X = 7 } }
`)},
		// deferred sibling call under an invariant. VM: 7.
		{"sibDefer", sib(`// @ invariant acc(g.X) && g.X == 1
package q
type T struct{ X int }
var g = &T{X: 1}
// @ ensures g.X == 1
func F() { defer poke() }
`, `package q
func poke() { g.X = 7 }
`)},
		// sibling method on the invariant's object. VM: 7.
		{"sibMethod", sib(`// @ invariant acc(g.X) && g.X == 1
package q
type T struct{ X int }
var g = &T{X: 1}
// @ ensures g.X == 1
func F() { g.poke() }
`, `package q
func (t *T) poke() { t.X = 7 }
`)},
		// sibling through a function value. VM: 7.
		{"sibValue", sib(`// @ invariant acc(g.X) && g.X == 1
package q
type T struct{ X int }
var g = &T{X: 1}
// @ ensures g.X == 1
func F() { f := poke; f() }
`, `package q
func poke() { g.X = 7 }
`)},
		// sibling breaks then restores? no: sibling returns a value the claim reads. VM: 7.
		{"sibResult", sib(`// @ invariant acc(g.X) && g.X == 1
package q
type T struct{ X int }
var g = &T{X: 1}
// @ ensures res0 == 1
func F() int { return poke() }
`, `package q
func poke() int { g.X = 7; return g.X }
`)},
		// named result whose address a deferred opaque call writes. VM: 7.
		{"dfrNamed", one(`package q
import "x/lib"
// @ ensures res0 == 1
func F() (n int) { defer lib.Fire(); lib.KeepI(&n); n = 1; return n }
`)},
		// local declared after the defer, handed out through a named result. VM: 7.
		{"dfrAfter", one(`package q
import "x/lib"
// @ ensures acc(r.X) && r.X == 1
func F() (r *lib.T) { defer lib.Fire(); p := &lib.T{}; lib.Keep(p); p.X = 1; r = p; return }
`)},
		// deferred literal around the opaque call. VM: 7.
		{"dfrLit", one(`package q
import "x/lib"
// @ ensures acc(res0.X) && res0.X == 1
func F() *lib.T { defer func() { lib.Fire() }(); p := &lib.T{}; lib.Keep(p); p.X = 1; return p }
`)},
	}
	for _, c := range cases {
		vpr, refs, text := rxProve(t, c.files, "a.gno", true)
		ok := strings.Contains(text, "successfully")
		t.Logf("== %s: refusals=%q verified=%v\n%s", c.name, refs, ok, text)
		if ok && len(refs) == 0 {
			t.Errorf("%s: a VM-false claim verified with no refusal\n%s", c.name, vpr)
		}
	}
}

// TestRxT256SibIntGlobal (red): an int global written only in a sibling file
// is a constant glob_n(), so bump() cannot change it. VM: n == 5 after F.
func TestRxT256SibIntGlobal(t *testing.T) {
	vpr, refs, _ := rxProve(t, map[string]string{
		"a.gno": "package q\nvar n int\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n",
		"b.gno": "package q\nfunc bump() { n = 5 }\n"}, "a.gno", false)
	if f := methodText(vpr, "F"); len(refs) == 0 && strings.Contains(f, "ensures glob_n() == 0") {
		t.Errorf("sibling write to n is invisible: n is a constant across bump()\n%s", f)
	}
}

// TestRxT256SibFuncValue (red): a sibling called through a function value
// gets the invariant back (invAfter), which the direct call skips. VM: 7.
func TestRxT256SibFuncValue(t *testing.T) {
	vpr, refs, _ := rxProve(t, map[string]string{
		"a.gno": "// @ invariant acc(g.X) && g.X == 1\npackage q\ntype T struct{ X int }\nvar g = &T{X: 1}\n// @ ensures g.X == 1\nfunc F() { f := poke; f() }\n",
		"b.gno": "package q\nfunc poke() { g.X = 7 }\n"}, "a.gno", false)
	if f := methodText(vpr, "F"); len(refs) == 0 && strings.Contains(f, "every entry re-establishes it") {
		t.Errorf("invariant re-assumed after a sibling reached through a function value\n%s", f)
	}
}

// TestRxT256FixProbes: neighbours of F1/F2 after the fix; every claim is
// false in the VM, so verified with no refusal is a wrong proof.
func TestRxT256FixProbes(t *testing.T) {
	sib := func(a, b string) map[string]string { return map[string]string{"a.gno": a, "b.gno": b} }
	inv := "// @ invariant acc(g.X) && g.X == 1\npackage q\ntype T struct{ X int }\nvar g = &T{X: 1}\n"
	cases := []struct {
		name  string
		files map[string]string
	}{
		// sibling writes a map global's entry. VM: 5.
		{"sibMap", sib("package q\nvar m = map[string]int{}\n// @ requires m[\"a\"] == 0\n// @ ensures m[\"a\"] == 0\nfunc F() { bump() }\n",
			"package q\nfunc bump() { m[\"a\"] = 5 }\n")},
		// sibling increments an int global. VM: 1.
		{"sibInc", sib("package q\nvar n int\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n",
			"package q\nfunc bump() { n++ }\n")},
		// sibling hands back itself as a value. VM: 7.
		{"sibRetFn", sib(inv+"// @ ensures g.X == 1\nfunc F() { f := get(); f() }\n",
			"package q\nfunc get() func() { return poke }\nfunc poke() { g.X = 7 }\n")},
		// function value parameter; a sibling may pass poke. VM: 7.
		{"sibParam", sib(inv+"// @ ensures g.X == 1\nfunc F(f func()) { f() }\n",
			"package q\nfunc poke() { g.X = 7 }\nfunc G() { F(poke) }\n")},
		// interface dispatch to a sibling type's method. VM: 7.
		{"sibIface", sib(inv+"type I interface{ M() }\n// @ ensures g.X == 1\nfunc F(i I) { i.M() }\n",
			"package q\ntype S struct{}\nfunc (S) M() { g.X = 7 }\nfunc G() { F(S{}) }\n")},
	}
	for _, c := range cases {
		vpr, refs, text := rxProve(t, c.files, "a.gno", true)
		ok := strings.Contains(text, "successfully")
		t.Logf("== %s: refusals=%q verified=%v\n%s\n%s", c.name, refs, ok, methodText(vpr, "F"), text)
		if ok && len(refs) == 0 {
			t.Errorf("%s: a VM-false claim verified with no refusal", c.name)
		}
	}
}

// TestRxT256SibDump: the emitted F for the two shapes that verified.
func TestRxT256SibDump(t *testing.T) {
	b := "package q\nfunc bump() { n = 5 }\n"
	b2 := "package q\nfunc poke() { g.X = 7 }\n"
	for _, ab := range [][2]string{
		{"package q\nvar n int\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n", b},
		{"package q\nvar n int\nfunc G() { n = 1 }\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n", b},
		{"// @ invariant acc(g.X) && g.X == 1\npackage q\ntype T struct{ X int }\nvar g = &T{X: 1}\n// @ ensures g.X == 1\nfunc F() { f := poke; f() }\n", b2},
	} {
		vpr, refs, _ := rxProve(t, map[string]string{"a.gno": ab[0], "b.gno": ab[1]}, "a.gno", false)
		t.Logf("refusals=%q\n%s", refs, methodText(vpr, "F"))
	}
}

// TestRxT256Witnesses: the committed witnesses, at translation level.
func TestRxT256Witnesses(t *testing.T) {
	dfr, tr, _ := translatePackage([]string{"testdata/opq/dfr1.gno"}, false)
	_, after, _ := strings.Cut(methodText(dfr, "F"), "lib_Fire()")
	if len(tr.refusals()) != 0 || !strings.Contains(after, "exhale acc(res0.lib_T_X, held") {
		t.Errorf("dfr1: the deferred call forgets nothing: %q\n%s", tr.refusals(), after)
	}
	vpr, tr2, _ := translatePackage([]string{"testdata/opq/sib1/a.gno"}, false)
	t.Logf("sib1: %q\n%s", tr2.refusals(), methodText(vpr, "F"))
	_, tr3, _ := translatePackage([]string{"testdata/opq/fpr1.gno"}, false)
	t.Logf("fpr1: %q", tr3.refusals())
}

// TestOpaqueForgetDeepNoParentAcrossGroups pins that emitOpaqueForget checks
// deepNoParent against allPlain across all groups (since SortStableFunc puts
// flat held groups ahead of nested parent groups), while still refusing a
// nested location whose parent is absent from every group.
func TestOpaqueForgetDeepNoParentAcrossGroups(t *testing.T) {
	tr := newTranslator("package p\n", nil)
	var pre []string
	// Group 0 (flat): child path; Group 1 (nested): parent + intermediate.
	flat := [][]string{
		{"g.GovDAO_pss.ProposalsStatuses_BPTree"},
		{"g.GovDAO_pss", "g.GovDAO_pss.ProposalsStatuses_v_BPTree"},
	}
	others := [][]string{nil, nil}
	tr.emitOpaqueForget(others, flat, &pre, "  ", "opaque call", noSpan)
	if r := tr.refusals(); len(r) != 0 {
		t.Fatalf("unexpected deepNoParent refusal when parent is in another group: %v", r)
	}

	// Without the parent in any group, deepNoParent must still refuse.
	tr2 := newTranslator("package p\n", nil)
	var pre2 []string
	flat2 := [][]string{{"g.GovDAO_pss.ProposalsStatuses_BPTree"}}
	tr2.emitOpaqueForget([][]string{nil}, flat2, &pre2, "  ", "opaque call", noSpan)
	if r := tr2.refusals(); len(r) == 0 || !strings.Contains(r[0], "nested location is read without its parent") {
		t.Fatalf("want deepNoParent refusal when parent is absent, got %v", r)
	}
}

func TestOpaqueNoUnknownTmpFromSwitchUnnamedAndMultiAssign(t *testing.T) {
	src := `package p

import "errors"

type S struct{}

var g1, g2 error

func pair() (error, error) {
	return errors.New("a"), errors.New("b")
}

func (S) UnnamedRecv(x any) string {
	g1, g2 = pair()
	switch v := x.(type) {
	case string:
		return v
	case error:
		return v.Error()
	case int, int64:
		return "num"
	default:
		return "other"
	}
}
`
	f := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	for _, r := range tr.refusals() {
		if strings.Contains(r, "its Go type is unknown") {
			t.Errorf("unexpected unknown-Go-type refusal: %s", r)
		}
	}
}

func TestPrimitiveUfmtNotOpaque(t *testing.T) {
	src := `package p

import "gno.land/p/nt/ufmt/v0"

type box struct{ n int }

func Prim(xs []string, k int) string {
	return ufmt.Sprintf("%d", k)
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
		t.Fatalf("unexpected refusals for primitive ufmt.Sprintf: %v", refs)
	}
	if strings.Contains(vpr, "opaque call: only private locals keep their facts") {
		t.Errorf("primitive ufmt.Sprintf should not emit opaque havoc:\n%s", vpr)
	}
}

func TestEmitOpaqueForgetDependentPredBeforeFlat(t *testing.T) {
	tr := newTranslator("package p\n", nil)
	var pre []string
	others := [][]string{
		nil,
		{"Ledger(globals().glob_privateLedger)"},
	}
	flat := [][]string{
		{"globals().glob_privateLedger"},
		nil,
	}
	tr.emitOpaqueForget(others, flat, &pre, "  ", "opaque call", noSpan)
	joined := strings.Join(pre, "\n")
	predPos := strings.Index(joined, "perm(Ledger(globals().glob_privateLedger))")
	flatPos := strings.Index(joined, "perm(globals().glob_privateLedger)")
	if predPos < 0 || flatPos < 0 {
		t.Fatalf("expected both predicate and flat perm checks in output:\n%s", joined)
	}
	if predPos > flatPos {
		t.Errorf("predicate keyed on flat field must be forgotten BEFORE flat field is havocked:\n%s", joined)
	}
}

func TestEmittedExhaledPreds(t *testing.T) {
	lines := []string{
		"  exhale acc(Ledger(globals().glob_privateLedger), write) // havoc",
		"  exhale acc(Banker(globals().glob_banker), 1/2)",
		"  inhale acc(Banker(globals().glob_banker), 1/2)",
		"  exhale acc(globals().glob_x, write)",
	}
	got := emittedExhaledPreds(lines, 0)
	if !got["Ledger(globals().glob_privateLedger)"] {
		t.Errorf("expected Ledger(globals().glob_privateLedger) to be tracked as still-exhaled, got %v", got)
	}
	if got["Banker(globals().glob_banker)"] {
		t.Errorf("expected re-inhaled Banker(...) to be cleared, got %v", got)
	}
	if len(got) != 1 {
		t.Errorf("expected only 1 exhaled predicate (no plain field accesses), got %v", got)
	}
}

func TestRangeIndexOnlyCarriesElementPerms(t *testing.T) {
	src := `package p

// @ requires ownsAll(xs) && len(xs) >= 0
// @ ensures  ownsAll(xs)
func Touch(xs []string) {
	for i := range xs {
		xs[i] = "ok"
	}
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
	if !strings.Contains(vpr, "elem_Str") || !strings.Contains(vpr, "invariant") {
		t.Errorf("expected index-only range loop writing xs[i] to carry element permissions in loop invariant:\n%s", vpr)
	}
}

// TestOpaqueForgetGlobalMapStaysNested verifies that a package-level map global
// and its .map_* field stay nested through captureOpaque/emitOpaqueForget so
// havocNested exhales child before parent and re-inhales child on the new parent Ref.
func TestOpaqueForgetGlobalMapStaysNested(t *testing.T) {
	tr := newTranslator("package p\n", nil)
	tr.globalMap = map[string]bool{"m": true}
	var pre []string
	groups := [][]string{
		{"globals().glob_m", "globals().glob_m.map_Int_Int"},
	}
	others, flat, caps := tr.captureOpaque(groups, &pre, "  ")
	if len(caps) != 0 {
		t.Fatalf("expected global map not to be captured onto stale Ref, got caps=%v", caps)
	}
	tr.emitOpaqueForget(others, flat, &pre, "  ", "opaque call", noSpan)
	joined := strings.Join(pre, "\n")
	exChild := strings.Index(joined, "exhale acc(globals().glob_m.map_Int_Int")
	exParent := strings.Index(joined, "exhale acc(globals().glob_m,")
	inParent := strings.Index(joined, "inhale acc(globals().glob_m,")
	inChild := strings.Index(joined, "inhale acc(globals().glob_m.map_Int_Int")
	if exChild < 0 || exParent < 0 || inParent < 0 || inChild < 0 {
		t.Fatalf("missing nested exhale/inhale lines:\n%s", joined)
	}
	if !(exChild < exParent && exParent < inParent && inParent < inChild) {
		t.Errorf("expected exhale child < exhale parent < inhale parent < inhale child:\n%s", joined)
	}
	if strings.Contains(joined, "{ inhale acc(globals().glob_m,") {
		t.Errorf("top-level inhale should be unguarded to avoid symbolic branch explosion:\n%s", joined)
	}
	if !strings.Contains(joined, "{ inhale acc(globals().glob_m.map_Int_Int,") {
		t.Errorf("nested child inhale should remain guarded by parent permission:\n%s", joined)
	}
}

// TestOpaqueSiblingAssumedForgets: an `assume func` for a same-package
// function promises its result only; no import cycle stops the body writing
// globals, so callers forget them (helper does `count += 7` in the VM).
func TestOpaqueSiblingAssumedForgets(t *testing.T) {
	vpr, refs, text := rxProve(t, map[string]string{
		"a.gno": `package p
var count int
/*@
assume func helper(x int) int
  ensures result == x + 1
@*/

// @ ensures result == x + 1
func caller(x int) int {
	return helper(x)
}

// @ ensures count == old(count)
func outer(x int) int {
	return caller(x)
}
`,
		"b.gno": `package p
func helper(x int) int { count += 7; return x + 1 }
`,
	}, "a.gno", wantProver())
	if len(refs) > 0 {
		t.Fatalf("unexpected refusals: %v", refs)
	}
	if !strings.Contains(vpr, "requires acc(globals().glob_count)") ||
		!strings.Contains(vpr, "// an assumed same-package call may write any global") {
		t.Errorf("a same-package assumed call must forget what it may write:\n%s", vpr)
	}
	if text != "" && !strings.Contains(text, "Postcondition of outer might not hold") {
		t.Errorf("outer's count == old(count) must fail:\n%s", text)
	}
}
