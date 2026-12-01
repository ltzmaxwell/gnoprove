package main

import (
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// reexamFixture writes files under a fresh directory in the worktree.
func reexamFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := os.MkdirTemp(".", "reexam-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// reexamMethod returns one emitted method's text.
func reexamMethod(vpr, name string) string {
	i := strings.Index(vpr, "method "+name+"(")
	if i < 0 {
		return ""
	}
	body := vpr[i:]
	if j := strings.Index(body[1:], "\nmethod "); j > 0 {
		body = body[:j+1]
	}
	if j := strings.Index(body, "\n}\n"); j > 0 {
		body = body[:j+2]
	}
	return body
}

func reexamStubs(vpr string) []string {
	var out []string
	for _, l := range strings.Split(vpr, "\n") {
		if strings.HasPrefix(l, "//") && strings.Contains(l, "Emit") {
			out = append(out, l)
		}
	}
	return out
}

const reexamSpoofChain = `package chain

var F func()

func Register(f func()) { F = f }

// Same signature as the stdlib Emit, but it runs a stored handler.
func Emit(typ string, attrs ...string) {
	if F != nil {
		F()
	}
}
`

const reexamB = `package rx

import "gno.land/p/rx/chain"

var g int

func Bump() { g = 2 }

func init() { chain.Register(Bump) }

// @ ensures res0 == 1
func B() int {
	g = 1
	chain.Emit("e")
	return g
}
`

// TestReexamTwoFileSameSpelling: file a imports the real chain, file b a
// look-alike package also named chain; both spell chain.Emit("e"). VM: B
// returns 2 (Emit runs Bump), so B must not come out with g kept.
func TestReexamTwoFileSameSpelling(t *testing.T) {
	for _, order := range [][2]string{{"a.gno", "b.gno"}, {"b.gno", "a.gno"}} {
		dir := reexamFixture(t, map[string]string{
			"p/gno.land/p/rx/chain/chain.gno": reexamSpoofChain,
			"a.gno":                           "package rx\n\nimport \"chain\"\n\nfunc A() { chain.Emit(\"e\") }\n",
			"b.gno":                           reexamB,
		})
		vpr, tr, err := translatePackage([]string{filepath.Join(dir, order[0]), filepath.Join(dir, order[1])}, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("order %v refusals: %v", order, tr.refusals())
		t.Logf("stubs: %q", reexamStubs(vpr))
		b := reexamMethod(vpr, "B")
		t.Logf("B:\n%s", b)
		if strings.Contains(b, "{") && !strings.Contains(b, "exhale") {
			t.Errorf("order %v: B keeps g across the look-alike Emit", order)
		}
		if !strings.Contains(strings.Join(tr.refusals(), "\n"), "share the Viper name chain_Emit") {
			t.Errorf("order %v: the clash was not refused", order)
		}
	}
}

// TestReexamSpoofStringSig: a realm-path look-alike chain with the stdlib's
// exact signature, alone. VM: B returns 2; g must be forgotten after Emit.
func TestReexamSpoofStringSig(t *testing.T) {
	b := strings.Replace(reexamB, "gno.land/p/rx/chain", "gno.land/r/rx/chain", 1)
	dir := reexamFixture(t, map[string]string{
		"p/gno.land/r/rx/chain/chain.gno": reexamSpoofChain,
		"b.gno":                           b,
	})
	vpr, tr, err := translatePackage([]string{filepath.Join(dir, "b.gno")}, false)
	if err != nil {
		t.Fatal(err)
	}
	m := reexamMethod(vpr, "B")
	t.Logf("refusals: %v\nstubs: %q\nB:\n%s", tr.refusals(), reexamStubs(vpr), m)
	if strings.Contains(vpr, "assumed clause-less contract") {
		t.Errorf("the look-alike Emit adopted the stdlib contract")
	}
	if strings.Contains(m, "{") && !strings.Contains(m, "exhale") {
		t.Errorf("B keeps g across the look-alike Emit")
	}
}

// TestReexamOwnNameClash: an own function whose Viper name is chain_Emit,
// beside a real chain.Emit call. VM: C returns 2.
func TestReexamOwnNameClash(t *testing.T) {
	dir := reexamFixture(t, map[string]string{
		"a.gno": `package rx

import "chain"

var g int

func chain_Emit(typ string) { g = 2 }

func A() { chain.Emit("e") }

// @ ensures res0 == 1
func C() int {
	g = 1
	chain_Emit("e")
	return g
}

// @ ensures res0 == 1
func D() int {
	g = 1
	chain.Emit("e")
	chain_Emit("e")
	return g
}
`,
	})
	vpr, tr, err := translatePackage([]string{filepath.Join(dir, "a.gno")}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("refusals: %v\nstubs: %q\nC:\n%s\nD:\n%s", tr.refusals(), reexamStubs(vpr), reexamMethod(vpr, "C"), reexamMethod(vpr, "D"))
	t.Logf("own chain_Emit:\n%s\nselfCheck: %q", reexamMethod(vpr, "chain_Emit"), selfCheck(vpr))
	for _, n := range []string{"C", "D"} {
		m := reexamMethod(vpr, n)
		if strings.Contains(m, "{") && !strings.Contains(m, ":= 2") && !strings.Contains(m, "chain_Emit(") {
			t.Errorf("%s does not reach the own chain_Emit", n)
		}
	}
}

// TestReexamEmitPanics: Emit panics on an odd attr count (X_emit,
// attrKeysAndValues). VM: R returns 0 (recovered), N panics.
func TestReexamEmitPanics(t *testing.T) {
	dir := reexamFixture(t, map[string]string{
		"a.gno": `package rx

import "chain"

func catch() { recover() }

// @ ensures r == 1
func R() (r int) {
	defer catch()
	chain.Emit("e", "k")
	r = 1
	return
}

// @ ensures r == 1
func R2() (r int) {
	defer func() { recover() }()
	chain.Emit("e", "k")
	r = 1
	return
}

// @ nopanic
func N() int {
	chain.Emit("e", "k")
	return 1
}

func plain() { panic("x") }

// @ ensures r == 1
func Ref() (r int) {
	defer catch()
	plain()
	r = 1
	return
}
`,
	})
	vpr, tr, err := translatePackage([]string{filepath.Join(dir, "a.gno")}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("refusals: %q\nstubs: %q", tr.refusals(), reexamStubs(vpr))
	if i := strings.Index(vpr, "  plain()"); i >= 0 {
		t.Logf("around plain(): %s", vpr[max(0, i-400):i+40])
	}
	for _, n := range []string{"R", "R2", "N", "Ref", "Ref_", "plain"} {
		t.Logf("%s:\n%s", n, reexamMethod(vpr, n))
	}
}

// TestReexamWitnessShapes: the committed witnesses, end to end in go test.
func TestReexamWitnessShapes(t *testing.T) {
	for _, c := range []struct {
		file    string
		adopted bool
	}{
		{"testdata/opq/emit1.gno", true},
		{"testdata/opq/emit2.gno", true},
		{"testdata/opq/emit3.gno", true},
		{"testdata/opq/spoof.gno", false},
	} {
		vpr, tr, err := translatePackage([]string{c.file}, false)
		if err != nil {
			t.Fatal(err)
		}
		want, _ := os.ReadFile(strings.TrimSuffix(c.file, ".gno") + ".vpr")
		t.Logf("%s refusals=%q golden-match=%v premises=%v oracle=%v", c.file, tr.refusals(), string(want) == vpr, tr.premises, tr.oracleChecked)
		gl, vl := strings.Split(string(want), "\n"), strings.Split(vpr, "\n")
		for i := 0; i < len(gl) && i < len(vl); i++ {
			if gl[i] != vl[i] {
				t.Logf("  first diff line %d: golden %q vs got %q (lens %d/%d)", i, gl[i], vl[i], len(gl), len(vl))
				break
			}
		}
		if got := strings.Contains(vpr, "assumed clause-less contract"); got != c.adopted {
			t.Errorf("%s: adopted=%v, want %v", c.file, got, c.adopted)
		}
		if !c.adopted && !strings.Contains(reexamMethod(vpr, "Spoofed"), "exhale") {
			t.Errorf("%s: the spoof call does not forget", c.file)
		}
	}
}

// TestReexamDynamicShapes: real chain.Emit through a function value, a
// defer, a dot import, an alias, a spread. Each must translate without
// listing a non-stdlib function as the premise.
func TestReexamDynamicShapes(t *testing.T) {
	dir := reexamFixture(t, map[string]string{
		"a.gno": `package rx

import (
	. "chain"
	ch "chain"
)

var g int

func Bump() { g = 2 }

// @ ensures res0 == 1
func Val() int {
	f := ch.Emit
	g = 1
	f("e")
	return g
}

// @ ensures res0 == 1
func Def() int {
	defer ch.Emit("e")
	g = 1
	return g
}

// @ ensures res0 == 1
func Dot() int {
	g = 1
	Emit("e", "k", "v")
	return g
}

// @ ensures res0 == 1
func Spread(xs []string) int {
	g = 1
	ch.Emit("e", xs...)
	return g
}
`,
	})
	vpr, tr, err := translatePackage([]string{filepath.Join(dir, "a.gno")}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("refusals: %v\nstubs: %q\npremises: %v oracle: %v", tr.refusals(), reexamStubs(vpr), tr.premises, tr.oracleChecked)
	for _, n := range []string{"Val", "Def", "Dot", "Spread"} {
		t.Logf("%s:\n%s", n, reexamMethod(vpr, n))
	}
}

func TestClauselessAssumeQualifies(t *testing.T) {
	cases := []struct {
		decl string
		want bool
	}{
		{"assume func chain.Emit(typ string, attrs ...string)", true},
		{"assume func p.F(s string, n int, ok bool)", true},
		{"assume func p.F()", true},
		{"assume func p.F(p *T)", false},
		{"assume func p.F(ps []*T)", false},
		{"assume func p.F(x any)", false},
		{"assume func p.F(fn func())", false},
		{"assume func p.F(m map[string]int)", false},
		{"assume func p.F(xs ...int)", false},
		{"assume func (r *T) F(x int)", false},
	}
	for _, c := range cases {
		if got := clauselessAssumeQualifies(c.decl); got != c.want {
			t.Errorf("clauselessAssumeQualifies(%q) = %v, want %v", c.decl, got, c.want)
		}
	}
}

// TestStdlibIdentity pins the origin predicate: only a directory that IS
// <stdlibRoot>/<path> counts, never one that merely contains gnovm/stdlibs.
func TestStdlibIdentity(t *testing.T) {
	root := filepath.FromSlash("/repo")
	std := filepath.Join(root, "gnovm", "stdlibs")
	cases := []struct {
		name, stdlibRoot, path, dir string
		want                        bool
	}{
		{"exact", std, "chain", filepath.Join(std, "chain"), true},
		{"nested subdir", std, "chain", filepath.Join(std, "proj", "p", "chain"), false},
		{"path owns nested dir", std, "proj/p/chain", filepath.Join(std, "proj", "p", "chain"), true},
		{"examples copies the name", std, "chain", filepath.Join(root, "examples", "gnovm", "stdlibs", "chain"), false},
		{"no root", "", "chain", filepath.Join(std, "chain"), false},
	}
	for _, c := range cases {
		if got := isStdlibDir(c.stdlibRoot, c.path, c.dir); got != c.want {
			t.Errorf("%s: isStdlibDir(%q, %q, %q) = %v, want %v", c.name, c.stdlibRoot, c.path, c.dir, got, c.want)
		}
	}
}

// TestStdlibOriginIsExact exercises the importer: a user chain under a
// directory that contains gnovm/stdlibs is not the stdlib package.
func TestStdlibOriginIsExact(t *testing.T) {
	root := t.TempDir()
	write := func(rel, pkg, body string) {
		dir := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "f.gno"), []byte("package "+pkg+"\n\n"+body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GNOROOT", root)
	write("gnovm/stdlibs/realchain", "realchain", "type T struct{ X int }\n")
	real := newGnoImporter(filepath.Join(root, "main.gno"))
	if _, err := real.Import("realchain"); err != nil {
		t.Fatal(err)
	}
	if !real.stdlib["realchain"] {
		t.Error("the shipped directory was not marked stdlib")
	}

	write("gnovm/stdlibs/proj/p/chain", "chain", "type T struct{ X int }\n\nfunc Emit(p *T) { p.X = 99 }\n")
	spoof := newGnoImporter(filepath.Join(root, "gnovm", "stdlibs", "proj", "main.gno"))
	pkg, err := spoof.Import("chain")
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Scope().Lookup("Emit") == nil {
		t.Fatal("the user chain did not resolve")
	}
	if spoof.stdlib["chain"] {
		t.Error("a user chain under a gnovm/stdlibs path was marked stdlib")
	}
}

// TestClauselessSignatureMatches pins the object-shape test: the resolved
// function must match the declaration's parameters and result list.
func TestClauselessSignatureMatches(t *testing.T) {
	str := types.Typ[types.String]
	p := func(typ types.Type) *types.Var { return types.NewVar(token.NoPos, nil, "", typ) }
	sig := func(recv *types.Var, params, results []*types.Var, variadic bool) *types.Signature {
		return types.NewSignatureType(recv, nil, nil, types.NewTuple(params...), types.NewTuple(results...), variadic)
	}
	emit := "assume func chain.Emit(typ string, attrs ...string)"
	cases := []struct {
		name, decl string
		sig        *types.Signature
		want       bool
	}{
		{"shipped", emit, sig(nil, []*types.Var{p(str), p(types.NewSlice(str))}, nil, true), true},
		{"pointer spoof", emit, sig(nil, []*types.Var{p(types.NewPointer(str))}, nil, false), false},
		{"non-variadic tail", emit, sig(nil, []*types.Var{p(str), p(str)}, nil, false), false},
		{"empty", "assume func p.F()", sig(nil, nil, nil, false), true},
		{"result matches", "assume func p.F(s string) int", sig(nil, []*types.Var{p(str)}, []*types.Var{p(types.Typ[types.Int])}, false), true},
		{"result differs", "assume func p.F(s string) int", sig(nil, []*types.Var{p(str)}, []*types.Var{p(str)}, false), false},
		{"method", "assume func (r *T) F(x int)", sig(p(types.NewPointer(str)), []*types.Var{p(types.Typ[types.Int])}, nil, false), false},
	}
	for _, c := range cases {
		if got := clauselessSignatureMatches(c.decl, c.sig); got != c.want {
			t.Errorf("%s: clauselessSignatureMatches(%q) = %v, want %v", c.name, c.decl, got, c.want)
		}
	}
}
