package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestNopanicWalkRefusesUnlistedForms feeds one body per form the allow-list
// does not name: each must be refused, and an ordinary body must not.
func TestNopanicWalkRefusesUnlistedForms(t *testing.T) {
	cases := []struct {
		name, body, want string
		info             func(*ast.BlockStmt) *types.Info
	}{
		{"go statement", "go g()", "GoStmt", nil},
		{"select", "select {}", "SelectStmt", nil},
		{"channel send", "ch <- 1", "SendStmt", nil},
		{"channel receive", "_ = <-ch", "a unary <-", nil},
		{"goto", "goto L\nL:\n_ = 0", "goto", nil},
		{"labelled break", "L: for {\nbreak L\n}", "a labelled branch", nil},
		{"func literal", "_ = func() {}", "FuncLit", nil},
		{"slice of array pointer", "_ = p[:]", "a slice of an array pointer", arrayPtrInfo},
		{"a plain body", "x := 1\n_ = x", "", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := "package main\nfunc F() {\n" + c.body + "\n}\n"
			f, err := parser.ParseFile(token.NewFileSet(), "x.gno", src, 0)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			body := f.Decls[0].(*ast.FuncDecl).Body
			var info *types.Info
			if c.info != nil {
				info = c.info(body)
			}
			got := ""
			ast.Inspect(body, func(n ast.Node) bool {
				if n == nil || got != "" {
					return false
				}
				what, ok := nopanicFormOK(n, info)
				if !ok {
					got = what
				}
				return ok
			})
			if got != c.want {
				t.Fatalf("refusal = %q, want %q", got, c.want)
			}
		})
	}
}

// arrayPtrInfo gives the slice's base the type *[3]int.
func arrayPtrInfo(body *ast.BlockStmt) *types.Info {
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	ast.Inspect(body, func(n ast.Node) bool {
		if s, ok := n.(*ast.SliceExpr); ok {
			info.Types[s.X] = types.TypeAndValue{Type: types.NewPointer(types.NewArray(types.Typ[types.Int], 3))}
		}
		return true
	})
	return info
}

// TestNopanicWalkCasesCommented is the allow-list's own check: every case in
// the type switch has to name the panic check it stands for.
func TestNopanicWalkCasesCommented(t *testing.T) {
	src, err := os.ReadFile("nopanic.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "nopanic.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	var sw *ast.TypeSwitchStmt
	for _, d := range file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Name.Name != "nopanicFormOK" {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if s, ok := n.(*ast.TypeSwitchStmt); ok && sw == nil {
				sw = s
			}
			return sw == nil
		})
	}
	if sw == nil {
		t.Fatal("nopanicFormOK has no type switch")
	}
	commented := map[int]bool{}
	for _, g := range file.Comments {
		for l := fset.Position(g.Pos()).Line; l <= fset.Position(g.End()).Line; l++ {
			commented[l] = true
		}
	}
	for _, c := range sw.Body.List {
		cc, ok := c.(*ast.CaseClause)
		if !ok {
			continue
		}
		if !commented[fset.Position(cc.Colon).Line] {
			t.Errorf("case at line %d has no comment naming its check", fset.Position(cc.Colon).Line)
		}
	}
}

// TestNopanicWalkWired proves the pass runs in translation: a function
// literal is a body form the allow-list does not name.
func TestNopanicWalkWired(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lit.gno")
	src := "package main\n\n// @ nopanic\nfunc F() { _ = func() {} }\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	if tr == nil {
		t.Fatal("no translator")
	}
	found := false
	for _, r := range tr.refusals() {
		if strings.Contains(r, "nopanic: FuncLit in F is unsupported") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no walker refusal, got %v", tr.refusals())
	}
}

// TestNopanicImplicitPointerStep refuses a selector that dereferences an
// embedded pointer the source leaves implicit; an explicit pointer guarded
// at the call or read is not refused (C9-1, A131).
func TestNopanicImplicitPointerStep(t *testing.T) {
	src := `package p

type Z struct{ n int }
func (Z) M() int { return 1 }
type T struct{ *Z }
type S struct{ T }
type Q struct{ z Z }

func F(s S, q Q, z *Z) int {
	_ = q.z.n
	_ = z.M()
	return s.M() + s.n
}
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.gno", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}}
	if _, err := new(types.Config).Check("p", fset, []*ast.File{f}, info); err != nil {
		t.Fatalf("check: %v", err)
	}
	got := []string{}
	ast.Inspect(f, func(n ast.Node) bool {
		if se, ok := n.(*ast.SelectorExpr); ok {
			if what, ok := nopanicFormOK(se, info); !ok {
				got = append(got, what)
			}
		}
		return true
	})
	want := "implicit pointer step in s.M implicit pointer step in s.n"
	if strings.Join(got, " ") != want {
		t.Fatalf("refusals = %q, want %q", got, want)
	}
}

// TestNopanicGoFuncSameLine locates a body by the func keyword's column, so
// two functions on one line cannot lend each other a body (C9-2).
func TestNopanicGoFuncSameLine(t *testing.T) {
	src := "package p\n\nfunc G() {}\nfunc H() { _ = 1 }; func F() { _ = 2 }\n"
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.gno", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	tr := &translator{ti: &typeIndex{self: "x.gno", goFset: fset, goFiles: []*ast.File{f}}}
	pos := func(name string) token.Position {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == name {
				return fset.Position(fn.Pos())
			}
		}
		t.Fatalf("no %s in the fixture", name)
		return token.Position{}
	}
	h, fp := pos("H"), pos("F")
	if h.Line != fp.Line {
		t.Fatalf("fixture: H and F do not share a line")
	}
	if got := tr.nopanicGoFuncAt(fp.Line, fp.Column, "F"); got == nil || got.Name.Name != "F" {
		t.Fatalf("column match gave %v, want F", got)
	}
	if got := tr.nopanicGoFuncAt(fp.Line, 1000, "F"); got == nil || got.Name.Name != "F" {
		t.Fatalf("name fallback gave %v, want F", got)
	}
	if got := tr.nopanicGoFuncAt(fp.Line, 1000, "nobody"); got != nil {
		t.Fatalf("unknown name matched %s", got.Name.Name)
	}
	// Two methods named M on one line: without the column no body is unique.
	src2 := "package p\ntype A int\ntype B int\nfunc (A) M() {}; func (B) M() {}\n"
	fs2 := token.NewFileSet()
	f2, err := parser.ParseFile(fs2, "y.gno", src2, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	tr2 := &translator{ti: &typeIndex{self: "y.gno", goFset: fs2, goFiles: []*ast.File{f2}}}
	line := fs2.Position(f2.Decls[3].Pos()).Line
	if got := tr2.nopanicGoFuncAt(line, 1000, "M"); got != nil {
		t.Fatalf("two candidates matched %s at line %d", got.Name.Name, line)
	}
}

// npifRun translates and verifies one fixture: the refusals, the nopanic
// list the certificate would carry, and the backend's failing lines.
type npifRun struct {
	refusals []string
	listed   []string
	text     string
	failing  []string // the .vpr lines the backend reported against
}

func npifProve(t *testing.T, file string) npifRun {
	t.Helper()
	return npifProveIn(t, "testdata/nopanic/if", file)
}

func npifProveIn(t *testing.T, dir, file string) npifRun {
	t.Helper()
	path := filepath.Join(dir, file)
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate %s: %v", file, err)
	}
	r := npifRun{refusals: tr.refusals()}
	if len(r.refusals) > 0 {
		return r
	}
	requireProver(t)
	if exec.Command("docker", "image", "inspect", image).Run() != nil {
		t.Skip("docker or the " + image + " image is not available")
	}
	vp := filepath.Join(t.TempDir(), strings.TrimSuffix(file, ".gno")+".vpr")
	if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}
	res := backendRun(vp, "")
	r.text = res.text
	var failed map[string]bool
	blocked := false
	if !strings.Contains(res.text, "successfully") {
		failed = failedMethods(res.text, vpr)
		blocked = !backendReported(res.text) || exceptionLine(res.text) != "" || unattributedFailure(res.text, vpr)
	}
	r.listed = tr.nopanicNames(failed, blocked)
	lines := strings.Split(vpr, "\n")
	for _, l := range strings.Split(res.text, "\n") {
		if strings.Contains(l, "warning") {
			continue
		}
		if m := posRe.FindStringSubmatch(l); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n >= 1 && n <= len(lines) {
				r.failing = append(r.failing, lines[n-1])
			}
		}
	}
	return r
}

// TestNopanicIf checks `// @ nopanic if C`: listed with its C when proved,
// never listed when a check fails inside C, refused where C may not reach.
func TestNopanicIf(t *testing.T) {
	refused := func(file, want string) func(t *testing.T) {
		return func(t *testing.T) {
			r := npifProve(t, file)
			for _, e := range r.refusals {
				if strings.Contains(e, want) {
					return
				}
			}
			t.Fatalf("no refusal %q, got %v", want, r.refusals)
		}
	}
	listed := func(file string, want ...string) func(t *testing.T) {
		return func(t *testing.T) {
			r := npifProve(t, file)
			if len(r.refusals) > 0 {
				t.Fatalf("refused: %v", r.refusals)
			}
			if strings.Join(r.listed, "|") != strings.Join(want, "|") {
				t.Fatalf("nopanic list = %q, want %q\n%s", r.listed, want, r.text)
			}
		}
	}
	notListed := func(file, check string) func(t *testing.T) {
		return func(t *testing.T) {
			r := npifProve(t, file)
			if len(r.refusals) > 0 {
				t.Fatalf("refused: %v", r.refusals)
			}
			if len(r.listed) != 0 {
				t.Fatalf("listed %q although a check fails", r.listed)
			}
			for _, l := range append(r.failing, r.text) {
				if strings.Contains(l, check) {
					return
				}
			}
			t.Fatalf("no failing check %q; failing lines %q\n%s", check, r.failing, r.text)
		}
	}
	t.Run("pass_div", listed("pass_div.gno", "F if b != 0"))
	t.Run("fail_inside_C", notListed("fail_inside_C.gno", "// nopanic: panic"))
	t.Run("refused_old", refused("refused_old.gno", "nopanic if: old(...) in F is unsupported"))
	t.Run("refused_quant", refused("refused_quant.gno", "nopanic if: a quantifier in F is unsupported"))
	t.Run("refused_realm", refused("refused_realm.gno", "nopanic if: a realm value in F is unsupported"))
	t.Run("ensures_outside_C", notListed("ensures_outside_C.gno", "Postcondition of F might not hold"))
	t.Run("entry_snapshot", notListed("entry_snapshot.gno", "// nopanic: panic"))
	t.Run("guarded_cut", notListed("guarded_cut.gno", "// nopanic: panic"))
	t.Run("npif_ill_defined", notListed("npif_ill_defined.gno", "Precondition of function pos"))
	t.Run("typeassert_uncond", notListed("typeassert_uncond.gno", "typeOf"))
	// A consistency error in G means nothing verified, F included.
	t.Run("consistency_error", func(t *testing.T) {
		notListed("consistency_error.gno", "duplicate identifier")(t)
		notListed("consistency_label.gno", "Duplicate identifier")(t)
		notListed("consistency_oldlabel.gno", "No matching identifier")(t)
		// A verification failure naming undeclaredCount is no consistency error.
		listed("name_undeclared.gno", "F if b != 0")(t)
	})
	t.Run("loop_return", func(t *testing.T) {
		listed("loop_return_ok.gno", "F if n < 50")(t)
		notListed("loop_return_bad.gno", "// nopanic: panic")(t)
	})
	t.Run("cert_string", func(t *testing.T) {
		r := npifProve(t, "pass_div.gno")
		if len(r.listed) != 1 || r.listed[0] != "F if b != 0" {
			t.Fatalf("certificate nopanic = %q, want exactly [\"F if b != 0\"]", r.listed)
		}
	})
	// The caller proves the callee's C on the call's own state and arguments.
	dep := "Deposit if total <= 9223372036854775807 - n"
	callerFails := func(file string, want ...string) func(t *testing.T) {
		return func(t *testing.T) {
			r := npifProve(t, file)
			if len(r.refusals) > 0 {
				t.Fatalf("refused: %v", r.refusals)
			}
			if strings.Join(r.listed, "|") != strings.Join(want, "|") {
				t.Fatalf("nopanic list = %q, want %q\n%s", r.listed, want, r.text)
			}
			for _, l := range r.failing {
				if strings.Contains(l, "// nopanic: callee condition") {
					return
				}
			}
			t.Fatalf("no failing callee condition; failing lines %q\n%s", r.failing, r.text)
		}
	}
	t.Run("caller_ok", listed("caller_ok.gno", dep, "Add"))
	t.Run("caller_bad", callerFails("caller_bad.gno", dep))
	t.Run("caller_plain", listed("caller_plain.gno", dep))
	t.Run("caller_state", callerFails("caller_state.gno", dep))
	t.Run("caller_sidearg", callerFails("caller_sidearg.gno", dep, "bump"))
	t.Run("caller_rec", func(t *testing.T) {
		listed("caller_rec_ok.gno", "F if n < 7")(t)
		callerFails("caller_rec_bad.gno")(t)
	})
	t.Run("global_only_in_C", listed("global_only_in_C.gno", "F if limit > 0"))
	// C is Gno at entry: a + 1 wraps at MaxInt64, so C holds there and F panics.
	t.Run("wrap_add", notListed("wrap_add.gno", "// nopanic: panic"))
	t.Run("wrap_ok", listed("wrap_ok.gno", "F if a >= 0 && a < 100"))
	// An untyped constant on the left takes n's type, so C wraps as the VM's sum.
	t.Run("wrap_const_left", listed("wrap_const_left.gno", "F if 9223372036854775807 + n < 0"))
	t.Run("wrap_const_left_bad", notListed("wrap_const_left_bad.gno", "// nopanic: panic"))
	// The outer sum wraps too when the typed operand sits under parens or a minus.
	for _, f := range []string{"nested_left", "nested_right", "unary_left", "unary_right"} {
		t.Run("wrap_const_"+f, notListed("atk_"+f+".gno", "// nopanic: panic"))
	}
	// len and cap are int in C, so len(s) + MaxInt64 wraps as on the VM.
	for _, f := range []string{"str_left", "str_right"} {
		t.Run("wrap_len_"+f, notListed("atk_len_"+f+".gno", "// nopanic: panic"))
	}
	t.Run("paren_cond", func(t *testing.T) {
		listed("paren_cond.gno", "F if (b != 0)")(t)
		refused("word_refused.gno", `nopanic if: the word "when" after nopanic in F is unsupported`)(t)
	})
	// -vacuity: a C that cannot hold under F's requires is an empty promise.
	vacuity := func(file string, want bool) func(t *testing.T) {
		return func(t *testing.T) {
			line, why := npifVacuityRun(t, file, 1)
			if vac := strings.Contains(line, "; vacuous;"); why != "" || vac != want {
				t.Fatalf("vacuous = %v (%s), want %v\n%s", vac, why, want, line)
			}
		}
	}
	t.Run("vacuity_empty_C", vacuity("vacuity_empty_C.gno", true))
	t.Run("vacuity_requires_clash", vacuity("vacuity_requires_clash.gno", true))
	t.Run("vacuity_ok", vacuity("vacuity_ok.gno", false))
	// the int range F's body inhales at entry is part of what C must meet
	t.Run("vacuity_range", func(t *testing.T) {
		vacuity("vacuity_range.gno", true)(t)
		vacuity("vacuity_urange.gno", true)(t)
	})
	// a global's or field's range is inhaled at its first read, after the cut
	t.Run("vacuity_global_range", vacuity("vacuity_global_range.gno", true))
	t.Run("vacuity_field_range", vacuity("vacuity_field_range.gno", true))
	t.Run("vacuity_pure_global", vacuity("vacuity_pure_global.gno", true))
	t.Run("vacuity_unread_global", vacuity("vacuity_unread_global.gno", true))
	// a width the file never used still gets its range function
	t.Run("vacuity_width_global", func(t *testing.T) {
		vacuity("vacuity_u8_global.gno", true)(t)
		vacuity("vacuity_u64_global.gno", true)(t)
	})
	// a user function named npif_G is not G's condition
	t.Run("vacuity_user_npif", func(t *testing.T) {
		line, why := npifVacuityRun(t, "vacuity_user_npif.gno", 1)
		if why != "" || strings.Contains(line, "vacuous") {
			t.Fatalf("vacuous marked (%s)\n%s", why, line)
		}
	})
}

// npifVacuityRun runs the npif probe over a fixture, wanting n probes, and
// hands back the NOPANIC line it leaves.
func npifVacuityRun(t *testing.T, file string, n int) (string, string) {
	t.Helper()
	vpr, tr, err := translatePackage([]string{filepath.Join("testdata/nopanic/if", file)}, false)
	if err != nil || len(tr.refusals()) > 0 {
		t.Fatalf("translate %s: %v %v", file, err, tr.refusals())
	}
	if _, probes := npifProbe(vpr, tr.nopanicCond, tr.npifGlobalFacts(vpr)); len(probes) != n {
		t.Fatalf("npif probes = %d, want %d", len(probes), n)
	}
	requireProver(t)
	if exec.Command("docker", "image", "inspect", image).Run() != nil {
		t.Skip("docker or the " + image + " image is not available")
	}
	_, _, why := npifVacuity(tr, filepath.Join(t.TempDir(), "p.vpr"), "", vpr)
	return tr.nopanicReport(nil, false, true), why
}

// TestNopanicConversion: the VM stops a conversion, written or not, of what
// another realm holds, and a library cannot tell whose value it was given.
func TestNopanicConversion(t *testing.T) {
	const top = "package p\n\ntype M map[string]int\n\ntype L []int\n\ntype B []byte\n\n// @ nopanic\n"
	for src, bad := range map[string]bool{
		"func F(k map[string]int) { _ = M(k) }":                             true,
		"func F(k map[string]int) {\n\tvar m M = k\n\t_ = m\n}":             true,
		"func F(k map[string]int) M { return k }":                           true,
		"func F(k M) map[string]int { return k }":                           true,
		"func G(k M) {}\n\n// @ nopanic\nfunc F(k map[string]int) { G(k) }": true,
		"func F() { _ = M(map[string]int{}) }":                              false,
		"func F() M { return map[string]int{} }":                            false,
		"func F() {\n\tx := []int{1}\n\t_ = L(x)\n}":                        false,
		"func F(k M) { _ = M(k) }":                                          false, // the same type: the VM drops it
		"func F(k M) M { return k }":                                        false,
		"func F(b []byte) string { return string(b) }":                      false,
		"func F(b B) string { return string(b) }":                           false,
		"func F(n int) int64 { return int64(n) }":                           false,
	} {
		_, errs := translateSrc(t, top+src+"\n")
		if got := strings.Contains(strings.Join(errs, "\n"), "nopanic: conversion"); got != bad {
			t.Errorf("refused %v, want %v: %v\n%s", got, bad, errs, src)
		}
	}
}

// TestNopanicStores: a function that never panics may still be stopped at the
// end of its call by what it stored, so that is printed.
func TestNopanicStores(t *testing.T) {
	for src, want := range map[string]string{
		"var kept any\n\n// @ nopanic\nfunc Keep(cur realm, x any) { kept = x }":                               "x",
		"var kept []int\n\n// @ nopanic\nfunc Keep(cur realm, n int, x []int) { kept = x }":                    "x",
		"var kept func()\n\n// @ nopanic\nfunc Keep(cur realm, x func()) { kept = x }":                         "x",
		"var kept any\n\nfunc put(x any) { kept = x }\n\n// @ nopanic\nfunc Keep(cur realm, x any) { put(x) }": "x",
		"var kept any\n\nfunc Keep(cur realm, x any) { kept = x }":                                             "",
		"var kept int\n\n// @ nopanic\nfunc Keep(cur realm, x int) { kept = x }":                               "",
		"var kept string\n\n// @ nopanic\nfunc Keep(cur realm, x string) { kept = x }":                         "",
		"var n int\n\n// @ nopanic\nfunc Keep(cur realm, x []int) { n = len(x) }":                              "",
	} {
		_, tr := runTempRealms(t, map[string]string{"w.gno": "// PKGPATH: gno.land/r/demo/sto\npackage sto\n\n" + src + "\n"}, "w.gno")
		got := ""
		for _, p := range tr.premises {
			if strings.HasPrefix(p, "nopanic: what Keep gets from ") {
				got, _, _ = strings.Cut(strings.TrimPrefix(p, "nopanic: what Keep gets from "), " may be stored")
			}
		}
		if got != want {
			t.Errorf("printed %q, want %q: %v\n%s", got, want, tr.errs, src)
		}
	}
}
