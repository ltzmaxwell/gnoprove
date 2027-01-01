package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPartOfABoxedField: a.b.c.x = v stores in a.b.c when a.b is an object of
// its own, not a whole new a.b, which its field cannot hold.
func TestPartOfABoxedField(t *testing.T) {
	out, errs := translateSrc(t, `package p

type C struct{ x, y int }

type B struct {
	c C
	n int
}

type A struct{ b B }

func peek(a *A) *B { return &a.b }

func set(a *A) { a.b.c.x = 3 }

func local() int {
	b := B{C{1, 2}, 5}
	p := &b
	b.c.y = 9
	return p.c.y
}
`)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, want := range []string{
		"a.A_b.B_c := C_v_mk(3, a.A_b.B_c.C_v_y)",
		"b_c.B_c := C_v_mk(b_c.B_c.C_v_x, 9)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

// errsOf is what readOf refuses.
func errsOf(t *testing.T, files map[string]string, want ...string) string {
	t.Helper()
	_, tr := readOf(t, files, want...)
	return strings.Join(tr.errs, "\n")
}

// readOf translates the files want of a folder that holds files.
func readOf(t *testing.T, files map[string]string, want ...string) (string, *translator) {
	t.Helper()
	dir := t.TempDir()
	for name, src := range files {
		name = filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var paths []string
	for _, w := range want {
		paths = append(paths, filepath.Join(dir, w))
	}
	out, tr, err := translatePackage(paths, false)
	if err != nil {
		t.Fatal(err)
	}
	return out, tr
}

// TestUncheckedFileFillsATree: a file this run does not check counts as one
// that writes the tree when it runs code of others, or a library's writer.
func TestUncheckedFileFillsATree(t *testing.T) {
	const w = `// PKGPATH: gno.land/r/demo/w
package w

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

var keep *avl.Tree

func Get() *avl.Tree { return keep }

// @ requires Tree(t)
func F(cur realm, t *avl.Tree) int {
	keep = t
	fill()
	if _, ok := t.Get("a").(int64); ok {
		return 1
	}
	return 2
}
`
	for other, bad := range map[string]bool{
		"var hook func()\n\nfunc SetHook(cur realm, f func()) { hook = f }\n\nfunc fill() { hook() }\n": true,
		"type set interface{ Set(string, any) bool }\n\nfunc fill() { set(keep).Set(\"a\", 1) }\n":      true,
		"var n int\n\nfunc fill() { n++ }\n": false,
	} {
		out, tr := readOf(t, map[string]string{"w.gno": w, "o.gno": "package w\n\n" + other}, "w.gno")
		if got := strings.Contains(out, "so it is not given back"); got != bad || len(tr.errs) > 0 {
			t.Errorf("the tree is forgotten: %v, want %v; refused: %s\n%s", got, bad, tr.errs, other)
		}
	}
}

// TestLibraryWritesHalfway: `for _, c.N = range xs` in a library is a store,
// and so is one through a pointer to a part, or into what an any or a struct
// that the library made holds. What it has only a copy of, it cannot write.
func TestLibraryWritesHalfway(t *testing.T) {
	const top = `// PKGPATH: gno.land/r/demo/w
package w

import "gno.land/p/demo/num"

// @ invariant c != nil && acc(c.N)#
var c = &num.C{}

var k = &num.K{X: c}

var m = num.NewM()

var p = m.P

var stop = true

func Do(cur realm, run func(func())) { run(Set) }

func Set() {
	%
	if stop {
		panic("x")
	}
	c = &num.C{}
}
`
	const lib = `package num

type C struct {
	N int
	A [2]int
}

func (c *C) Get() int { return c.N }

func (c *C) Range() {
	for _, c.N = range []int{5} {
	}
}

func set(p *int) { *p = 5 }

func (c *C) Part() { set(&c.N) }

func (c *C) Slice() {
	s := c.A[:]
	s[0] = 5
}

type K struct{ X any }

func (k *K) Fire() { k.X.(*C).N = 5 }

func (k *K) Look() int { return k.X.(*C).N }

type D struct{ N int }

type M struct{ P *D }

func NewM() *M { return &M{P: &D{}} }

func (m *M) Set() { m.P.N = 5 }

func (c C) Copy() int { c.N = 5; return c.N }

func Frame(_ int, rlm realm) { _ = rlm }
`
	const zero, made = " && c.N == 0", "\n// @ invariant p != nil && acc(p.N) && p.N == 0"
	for _, x := range []struct {
		rule, call string
		bad        bool
	}{
		{zero, "c.Range()", true}, {zero, "c.Part()", true}, {zero, "c.Slice()", true}, {zero, "k.Fire()", true},
		{zero, "c.Get()", false}, {zero, "k.Look()", false}, {zero, "c.Copy()", false},
		{made, "m.Set()", true}, {zero, "m.Set()", false}, {"", "c.Range()", false},
	} {
		_, tr := runTempRealms(t, map[string]string{
			"p/gno.land/p/demo/num/gnomod.toml": "module = \"gno.land/p/demo/num\"\ngno = \"0.9\"\n",
			"p/gno.land/p/demo/num/num.gno":     lib,
			"w.gno":                             strings.NewReplacer("%", x.call, "#", x.rule).Replace(top),
		}, "w.gno")
		errs := strings.Join(tr.errs, "\n")
		if got := strings.Contains(errs, "stop its panic"); got != x.bad || !x.bad && errs != "" {
			t.Errorf("%s under %q: refused %v, want %v\n%s", x.call, x.rule, got, x.bad, errs)
		}
	}
}

// TestRuleReadInEveryFile: a rule of the package may not name a package by a
// name that another file gives to another one.
func TestRuleReadInEveryFile(t *testing.T) {
	files := map[string]string{"gnowork.toml": ""}
	for _, d := range []string{"one", "two"} {
		at := "gno.land/p/demo/" + d + "/cfg/"
		files[at+"gnomod.toml"] = "module = \"gno.land/p/demo/" + d + "/cfg\"\ngno = \"0.9\"\n"
		files[at+"cfg.gno"] = "package cfg\n\nconst Max = 5\n\nvar Top = 5\n"
	}
	const at = "gno.land/p/demo/w/"
	files[at+"gnomod.toml"] = "module = \"gno.land/p/demo/w\"\ngno = \"0.9\"\n"
	const a = "package w\n\nimport \"gno.land/p/demo/one/cfg\"\n\n"
	const rest = "type Box struct{ n int }\n\nfunc (b *Box) Get() int { return b.n }\n\nfunc want() int { return cfg.Top }\n"
	for _, c := range []struct {
		a, b string
		bad  bool
	}{
		{"// @ invariant Box(b): b.n == cfg.Top\n\n" + rest, "two", true},
		{"// @ invariant Box(b): b.n == cfg.Top\n\n" + rest, "one", false},
		{"// @ rule top: cfg.Top == 5\n\n" + rest, "two", true},
		{rest, "two", false},
	} {
		files[at+"a.gno"] = a + c.a
		files[at+"b.gno"] = "package w\n\nimport \"gno.land/p/demo/" + c.b + "/cfg\"\n\nfunc New() *Box { return &Box{n: cfg.Top} }\n"
		errs := errsOf(t, files, at+"a.gno", at+"b.gno")
		if got := strings.Contains(errs, "every file reads this rule"); got != c.bad || !c.bad && errs != "" {
			t.Errorf("refused %v, want %v\n%s\n%s", got, c.bad, c.a, errs)
		}
	}
}

// TestRulesFilesAgree: every nopanic line of a function counts, whichever file
// it is in, and a rules file imports what the source does.
func TestRulesFilesAgree(t *testing.T) {
	defer func(was string) { sidecarSpecFlag = was }(sidecarSpecFlag)
	const f = "func F(x int) int {\n\tif x > 0 {\n\t\treturn 1\n\t}\n\treturn 2\n}\n"
	const sig = "func F(x int) int\n"
	for _, c := range []struct {
		src   string
		rules []string
		want  string
	}{
		{"// @ nopanic\n" + f, []string{"// @ nopanic if x > 0\n" + sig}, "a second nopanic line"},
		{f, []string{"// @ nopanic if x > 0\n" + sig, "// @ nopanic if x < 0\n" + sig}, "a second nopanic line"},
		{f, []string{"// @ nopanic\n" + sig}, ""},
		{"// @ pure\nfunc F(x int) int { return x }\n", []string{"// @ nopanic if x > 0\n" + sig}, "a pure function"},
		{f, []string{"import \"strings\"\n\n// @ ensures strings.Contains(\"a\", \"a\")\n" + sig}, "imports strings, which the source does not"},
	} {
		dir := t.TempDir()
		var paths []string
		for i, r := range c.rules {
			p := filepath.Join(dir, string(rune('a'+i))+".spec.gno")
			if err := os.WriteFile(p, []byte("package p\n\n"+r), 0o644); err != nil {
				t.Fatal(err)
			}
			paths = append(paths, p)
		}
		sidecarSpecFlag = strings.Join(paths, ",")
		errs := errsOf(t, map[string]string{"p.gno": "package p\n\n" + c.src}, "p.gno")
		if !strings.Contains(errs, c.want) || c.want == "" && errs != "" {
			t.Errorf("want %q, got %q", c.want, errs)
		}
	}
}

// TestPointerThatLeadsToItself: the VM dies when it reads one, so no function
// of a file that makes one is nopanic.
func TestPointerThatLeadsToItself(t *testing.T) {
	refusedOrNot(t, "package p\n\n", "a pointer that may lead back to itself", map[string]bool{
		"// @ nopanic\nfunc F() bool {\n\tvar x any\n\tx = &x\n\treturn x != nil\n}":                         true,
		"type Q *Q\n\n// @ nopanic\nfunc F() bool {\n\tvar q Q\n\tq = &q\n\treturn q == nil\n}":              true,
		"func F() bool {\n\tvar x any\n\tx = &x\n\treturn x != nil\n}":                                       false,
		"// @ nopanic\nfunc F() bool {\n\tvar x any\n\tx = 3\n\treturn x != nil\n}":                          false,
		"type N struct{ next *N }\n\n// @ nopanic\nfunc F(n *N) bool {\n\treturn n != nil && n.next == n\n}": false,
	})
}

// TestAnyFromOutsideIsRead: which steps follow what an any holds, as tried on
// the VM with one that leads back to itself; the premise is printed for those.
func TestAnyFromOutsideIsRead(t *testing.T) {
	const top = "package p\n\ntype S struct {\n\tn int\n\tV any\n}\n\n"
	for src, want := range map[string]bool{
		"func F(p *any) bool { return p != nil }":                              true,
		"func F(p **any) bool { return p != nil }":                             true,
		"func F(p *S) { p.V = nil }":                                           true,
		"func F(s, u S) bool { return s == u }":                                true,
		"func F(s S) int { return s.n }":                                       false,
		"func F(s S) S { return s }":                                           false,
		"func F(xs []any) int { return len(xs) }":                              false,
		"func F(xs []any) int { n := 0; for range xs { n++ }; return n }":      false,
		"func F(m map[string]any) { delete(m, \"a\") }":                        true,
		"func F(m map[string]any) bool { _, ok := m[\"a\"]; return ok }":       true,
		"func (s *S) F() any { return s.V }":                                   true,
		"type H struct{ v any }\n\nfunc (h *H) F() bool { return h.v == nil }": false,
	} {
		// The nopanic line belongs above F, whatever stands before it.
		_, tr := translateSrcWithTranslator(t, top+strings.Replace(src, "func ", "// @ nopanic\nfunc ", 1)+"\n")
		out := strings.Join(tr.premises, "\n")
		if got := strings.Contains(out, "leads back to itself through pointers alone"); got != want {
			t.Errorf("premise %v, want %v for\n%s\n%s\n%v", got, want, src, out, tr.refusals())
		}
	}
}

// TestLineInsideAStatement: a rule in the middle of a statement speaks of a
// moment that no line of the translation has.
func TestLineInsideAStatement(t *testing.T) {
	const top = "package p\n\ntype A struct{ n int }\n\nfunc (a A) F(p *int) A {\n\t*p = 2\n\treturn a\n}\n\n"
	refusedOrNot(t, top, "is attached to nothing", map[string]bool{
		"func T(a A, k int) int {\n\treturn a.\n\t\t// @ assert k == 2\n\t\tF(&k).\n\t\tn\n}":     true,
		"func T(a A, k int) int {\n\tx := a.\n\t\t// @ assert k == 2\n\t\tF(&k).n\n\treturn x\n}": true,
		"func T(a A, k int) int {\n\t// @ assert k == k\n\treturn a.\n\t\tF(&k).\n\t\tn\n}":       false,
	})
}

// TestReceiverOfAMethodValue: f := x.M reads x at once, and stops when it cannot.
func TestReceiverOfAMethodValue(t *testing.T) {
	const top = "package p\n\ntype T struct{ x int }\n\nfunc (t T) V() int { return t.x }\n\nfunc (t *T) P() int { return 1 }\n\ntype R struct{ t T }\n\n// @ nopanic\n"
	for src, want := range map[string]string{
		"func F(p *R) bool {\n\tf := p.t.V\n\treturn f != nil\n}":         "assert p != null // nopanic: nil",
		"func F(p *R) bool {\n\tf := p.t.P\n\treturn f != nil\n}":         "the method value .P keeps the address of p.t",
		"func F(n int) bool {\n\tf := (T{1 / n}).V\n\treturn f != nil\n}": "assert n != 0 // nopanic: division",
		"func F(a any) bool {\n\tf := a.(T).V\n\treturn f != nil\n}":      "assert typeOf(a) == ",
	} {
		out, errs := translateSrc(t, top+src+"\n")
		if refused := strings.HasPrefix(want, "the method value"); refused {
			out, errs = strings.Join(errs, "\n"), nil
		}
		if len(errs) > 0 || !strings.Contains(out, want) {
			t.Errorf("no %q for\n%s\n%v\n%s", want, src, errs, out)
		}
	}
}

// TestMeasuredArray: the length of an array is a constant to Go, but the VM
// evaluates the array, and stops when it cannot.
func TestMeasuredArray(t *testing.T) {
	const top = "package p\n\ntype P struct{ a [2]int }\n\ntype N int\n\n// @ nopanic\n"
	refusedOrNot(t, top, "the translation leaves it out", map[string]bool{
		"func F(p *P) int { return -len(p.a) }":                                        true,
		"func F(p *P) N { return N(len(p.a)) }":                                        true,
		"func F(n int) int { return -cap([1]int{1 / n}) }":                             true,
		"func F(p P) int { return -len(p.a) }":                                         false,
		"// @ requires p != nil && acc(p.a)\nfunc F(p *P) int { return len(p.a) + 1 }": false,
	})
}

// TestLeftOut: a function is refused when a call of its body, or under nopanic
// anything that may panic, was not read; what cannot act may be left out.
func TestLeftOut(t *testing.T) {
	const top = "package p\n\ntype R struct{ x int }\n\nfunc g() int { return 1 }\n\n"
	for src, want := range map[string]string{
		"func F(x int) { x = g() }":                               "`g()` at line 7",
		"func F(xs []int) { xs = append(xs, 1) }":                 "`append(xs, 1)` at line 7",
		"func F(xs []int, x int) { x = len(xs) / x }":             "",
		"func F(p *R) { p.x = 1 }":                                "",
		"func F(x int) { panic(g()) }":                            "",
		"// @ nopanic\nfunc F(x int) { x = 1 / x }":               "`1 / x` at line 8",
		"// @ nopanic\nfunc F(p *R, x int) { x = p.x }":           "`p.x` at line 8",
		"// @ nopanic\nfunc F(xs []int, x int) { x = xs[x] }":     "`xs[x]` at line 8",
		"// @ nopanic\nfunc F(a any, x R) { x = a.(R) }":          "`a.(R)` at line 8",
		"// @ nopanic\nfunc F(a, b any, x bool) { x = a == b }":   "`a == b` at line 8",
		"// @ nopanic\nfunc F(a any, x bool) { _, x = a.(R) }":    "",
		"// @ nopanic\nfunc F(a any) { switch a.(type) {} }":      "",
		"// @ nopanic\nfunc F(p *[2]int, x int) { x = -len(*p) }": "`*p` at line 8",
		"// @ nopanic\nfunc F(xs [2]int, x int) { x = -len(xs) }": "",
		"// @ nopanic\nfunc F(x, y int) { x = y }":                "",
	} {
		_, tr := readOf(t, map[string]string{"p.gno": top + src + "\n"}, "p.gno")
		fd := tr.ptFuncs["F"]
		if fd == nil {
			t.Fatal("no F")
		}
		tr.errs, tr.inMethod, tr.curFD, tr.seen = nil, "F", fd, nil
		tr.leftOut(fd, false)
		errs := strings.Join(tr.errs, "\n")
		if !strings.Contains(errs, want) || want == "" && errs != "" {
			t.Errorf("want %q, got %q for %s", want, errs, src)
		}
	}
}
