package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const reentryNote = "// a call through an interface can re-enter and change this"

// forgets reports whether vpr forgets loc at a call that may come back in.
func forgets(vpr, loc string) bool {
	for _, line := range strings.Split(vpr, "\n") {
		if strings.Contains(line, "exhale acc("+loc+",") && strings.Contains(line, reentryNote) {
			return true
		}
	}
	return false
}

// TestStartupClosureIsADoor: an outsider holds a literal the package started
// with, so what it writes is forgotten at a call that may come back in.
func TestStartupClosureIsADoor(t *testing.T) {
	const head = "package p\n\ntype Hook interface{ Ping() }\n\nvar total int\n\nfunc set(n int) { total = n }\n\n"
	const run = "\n// @ ensures total == old(total)\nfunc Run(h Hook) { h.Ping() }\n"
	for name, c := range map[string]struct {
		decl string
		want bool
	}{
		"writes":        {"var Set = func(n int) { total = n }\n", true},
		"through a map": {"var sets = map[string]func(int){\"a\": func(n int) { total = n }}\n", true},
		"by a helper":   {"var Set = func(n int) { set(n) }\n", true},
		"only reads":    {"var Get = func() int { return total }\n", false},
		"ran already":   {"var first = func() int { return 1 }()\n", false},
	} {
		src := head + c.decl + run
		if !c.want {
			src = strings.Replace(src, "func set(n int) { total = n }\n", "func init() { total = 1 }\n", 1)
		}
		vpr, errs := translateSrc(t, src)
		if len(errs) > 0 {
			t.Errorf("%s: refused: %v", name, errs)
		}
		if got := forgets(vpr, "globals().glob_total"); got != c.want {
			t.Errorf("%s: total forgotten = %v, want %v", name, got, c.want)
		}
	}
}

// TestLatchSeesClosures: a literal that leaves and writes what the latch
// protects must require the latch clear, as an exported writer must.
func TestLatchSeesClosures(t *testing.T) {
	const src = "// @ noreentry locked\npackage p\n\ntype Hook interface{ Ping() }\n\nvar locked bool\nvar total int\n\n%s\n" +
		"// @ requires !locked\n// @ ensures total == old(total) && !locked\nfunc Run(h Hook) {\n\tlocked = true\n\th.Ping()\n\tlocked = false\n}\n"
	for name, decl := range map[string]string{
		"set by init":     "var Set func(int)\n\nfunc init() { Set = func(n int) { total = n } }\n",
		"initial value":   "var Set = func(n int) { total = n }\n",
		"handed out":      "// @ requires !locked\nfunc Setter() func(int) { return func(n int) { total = n } }\n",
		"exported writer": "func Set(n int) { total = n }\n",
	} {
		_, errs := translateSrc(t, strings.Replace(src, "%s", decl, 1))
		if !strings.Contains(strings.Join(errs, "\n"), "`noreentry locked` is not upheld") {
			t.Errorf("%s: the latch was upheld: %v", name, errs)
		}
	}
	ok := "// @ requires !locked\nfunc Set(n int) { total = n }\n\nfunc init() { total = 1 }\n"
	if _, errs := translateSrc(t, strings.Replace(src, "%s", ok, 1)); len(errs) > 0 {
		t.Errorf("an honest latch was refused: %v", errs)
	}
}

// TestOutsiderOwnsObject: whoever owns an object may replace it whole, so an
// unwritten field is kept only where no outsider can own one.
func TestOutsiderOwnsObject(t *testing.T) {
	const src = "package p\n\ntype Hook interface{ Ping() }\n\ntype T struct{ amt int }\n\n%s\n" +
		"// @ requires reads(b.amt)\n// @ ensures reads(b.amt) && b.amt == old(b.amt)\nfunc (b *T) Pay(h Hook) { h.Ping() }\n"
	if vpr, _ := translateSrc(t, strings.Replace(src, "%s", "func New(v int) *T { return &T{amt: v} }\n", 1)); !forgets(vpr, "b.T_amt") {
		t.Error("an exported type kept its field across the call")
	}
	hidden := strings.NewReplacer("type T ", "type box ", "*T", "*box", "&T", "&box").Replace(src)
	if vpr, _ := translateSrc(t, strings.Replace(hidden, "%s", "func New(v int) *box { return &box{amt: v} }\n", 1)); !forgets(vpr, "b.box_amt") {
		t.Error("an unexported type an exported function returns kept its field")
	}
	if vpr, _ := translateSrc(t, strings.Replace(hidden, "%s", "func mk(v int) *box { return &box{amt: v} }\n", 1)); forgets(vpr, "b.box_amt") {
		t.Error("a type no outsider can reach lost its field")
	}
}

// TestSiblingFileWrites: one file of a package is checked with what the
// package's other files write in view.
func TestSiblingFileWrites(t *testing.T) {
	run := func(sib, src string) (string, string) {
		t.Helper()
		dir := t.TempDir()
		for n, s := range map[string]string{"a.gno": src, "b.gno": sib} {
			if err := os.WriteFile(filepath.Join(dir, n), []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		vpr, tr, err := translatePackage([]string{filepath.Join(dir, "a.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		return vpr, strings.Join(tr.errs, "\n")
	}
	const hook = "type Hook interface{ Ping() }\n\nvar total int\n\n"
	const pay = "package p\n\n" + hook + "// @ ensures total == old(total)\nfunc Pay(h Hook) { h.Ping() }\n"
	if vpr, _ := run("package p\n\nfunc SetTotal(n int) { total = n }\n", pay); !forgets(vpr, "globals().glob_total") {
		t.Error("a sibling's writer was not seen")
	}
	if vpr, _ := run("package p\n\nfunc init() { total = 3 }\n\nfunc Total() int { return total }\n", pay); forgets(vpr, "globals().glob_total") {
		t.Error("a sibling's init counted as a writer")
	}
	const inv = "package p\n\n// @ invariant total >= 0\nvar total int\n\nfunc Total() int { return total }\n"
	if _, errs := run("package p\n\nfunc Break() { total = -1 }\n", inv); !strings.Contains(errs, "because Break in b.gno writes total") {
		t.Errorf("the invariant was kept: %s", errs)
	}
	if _, errs := run("package p\n\nfunc Twice() int { return 2 * total }\n", inv); errs != "" {
		t.Errorf("a sibling that only reads: %s", errs)
	}
	const inner = "package p\n\n// @ invariant Inner(i): i.f == 0\ntype Inner struct{ f int }\n\ntype Outer struct {\n\tIn Inner\n\tInner\n\tA [2]Inner\n}\n\n" +
		"// @ requires i != nil\n// @ ensures result == 0\nfunc Look(i *Inner) int { return i.f }\n"
	for sib, bad := range map[string]bool{
		"func Bad(o *Outer) { o.f = 9 }":                                  true,
		"func Bad(o *Outer) { *o = Outer{In: Inner{9}} }":                 true,
		"func Bad(o *Outer) { o.A[0] = Inner{9} }":                        true,
		"func Bad(o *Outer) { o.A[1].f++ }":                               true,
		"func Bad(o []Inner) { copy(o, []Inner{{9}}) }":                   true,
		"func Bad() *Inner { return &Inner{9} }":                          true,
		"func Bad(m map[string]Outer) { m[\"a\"] = Outer{In: Inner{9}} }": true,
		"type o2 struct{ f int }\nfunc Bad(i *Inner) { (*o2)(i).f = 9 }":  true,
		"func Read(o *Outer) int { return o.f + o.A[0].f }":               false,
	} {
		_, errs := run("package p\n\n"+sib+"\n", inner)
		if got := strings.Contains(errs, "is not checked in this run"); got != bad {
			t.Errorf("%s: refused %v, want %v: %s", sib, got, bad, errs)
		}
	}
	// The same names again: a variant kept beside the file, not its package.
	if _, errs := run(strings.Replace(inv, "func Total() int { return total }", "func Break() { total = -1 }", 1), inv); errs != "" {
		t.Errorf("a second copy in the folder: %s", errs)
	}
}

// TestEntryForgetsClosureEnv: an exported entry that runs a stored callback may
// be called again, so what the callback captured is forgotten with the rest.
func TestEntryForgetsClosureEnv(t *testing.T) {
	const src = "package p\n\n/*@\ncontract NotifyHook(amount int64)\n*/\n\n//@ slot NotifyHook\nvar onPayout func(int64)\n\n" +
		"//@ preserves onPayout != nil ==> owns(ClosureEnv(onPayout))\nfunc Payout(amount int64) {\n\tif onPayout != nil {\n\t\tonPayout(amount)\n\t}\n}\n"
	if vpr, errs := translateSrc(t, src); len(errs) > 0 || !strings.Contains(vpr, "exhale acc(ClosureEnv(glob_onPayout())") {
		t.Errorf("ClosureEnv(onPayout) is kept across the callback: %v", errs)
	}
}

// TestExportedVarWrittenThroughItsAddress: outside code can hand &p.X to a
// function of the package that writes through a pointer, so X is forgotten at a
// call that may come back in; with no way in for that address, X is a constant.
func TestExportedVarWrittenThroughItsAddress(t *testing.T) {
	const head = "package p\n\nimport \"errors\"\n\nvar _ = errors.New\n\ntype Hook interface{ Ping() }\n\ntype num int\n\nfunc (n *num) Add() { *n++ }\n\n"
	const run = "\n// @ ensures X == old(X)\nfunc Run(h Hook) { h.Ping() }\n"
	for name, c := range map[string]struct {
		decl string
		want bool
	}{
		"pointer":         {"var X = 100\n\nfunc Zero(q *int) { *q = 7 }\n", true},
		"named pointer":   {"type ptr *int\n\nvar X = 100\n\nfunc Zero(q ptr) { *q = 7 }\n", true},
		"another type":    {"type other int\n\nvar X = 100\n\nfunc Zero(q *other) { *q = 7 }\n", false},
		"any":             {"var X = 100\n\nfunc Zero(q any) { *(q.(*int)) = 7 }\n", true},
		"variadic":        {"var X = 100\n\nfunc Zero(q ...*int) { *q[0] = 7 }\n", true},
		"in a struct":     {"type Box struct{ P *int }\n\nvar X = 100\n\nfunc Zero(b Box) { *b.P = 7 }\n", true},
		"returned":        {"type Get interface{ Int() *int }\n\nvar X = 100\n\nfunc Zero(g Get) { *g.Int() = 7 }\n", true},
		"its own method":  {"var X num\n", true},
		"literal":         {"var X = 100\n\nvar zero = func(q *int) { *q = 7 }\n", true},
		"no way in":       {"var X = 100\n\nfunc Get(n int) int { return X + n }\n", false},
		"other pointer":   {"var X = 100\n\nfunc Zero(q *string) { *q = \"\" }\n", false},
		"error":           {"var X = errors.New(\"x\")\n\nfunc Fail(e error) error { return X }\n", false},
		"a private field": {"type box struct{ held any }\n\nvar X = 100\n\nfunc (b *box) Get() any { return b.held }\n", false},
		"unexported int":  {"var x = 100\n\nconst X = 1\n\nfunc Zero(q *int) { *q = 7 }\n", false},
	} {
		vpr, errs := translateSrc(t, head+c.decl+run)
		if len(errs) > 0 {
			t.Errorf("%s: refused: %v", name, errs)
		}
		if got := forgets(vpr, "globals().glob_X"); got != c.want {
			t.Errorf("%s: X forgotten = %v, want %v", name, got, c.want)
		}
	}
}

// TestLibraryVarIsFrozen: nothing can write a /p/ package's variable once it is
// deployed, its own functions included.
func TestLibraryVarIsFrozen(t *testing.T) {
	const src = "// PKGPATH: gno.land/%s/me/q\npackage q\n\ntype Hook interface{ Ping() }\n\nvar X = 100\n\nfunc Zero(q *int) { *q = 7 }\n\n" +
		"// @ ensures X == old(X)\nfunc Run(h Hook) { h.Ping() }\n"
	for kind, want := range map[string]bool{"r": true, "p": false} {
		vpr, errs := translateSrc(t, strings.Replace(src, "%s", kind, 1))
		if len(errs) > 0 {
			t.Errorf("%s: refused: %v", kind, errs)
		}
		if got := strings.Contains(vpr, "globals().glob_X"); got != want {
			t.Errorf("%s: X is a location = %v, want %v", kind, got, want)
		}
	}
}

// TestBadArrayLengthCostsItsFunctions: -partial calls a function verified when
// nothing refused it, so a length go/types rounds is charged to its readers.
func TestBadArrayLengthCostsItsFunctions(t *testing.T) {
	src, err := os.ReadFile("testdata/c7/bigarr/bigarr.gno")
	if err != nil {
		t.Fatal(err)
	}
	inPkg := string(src)
	local := strings.Replace(inPkg, "var g [int(X-Y) + 1]int64", "var g [1]int64", 1)
	for name, c := range map[string]struct {
		src  string
		want []string
	}{
		"in a package variable": {inPkg, nil},
		"in one function":       {local, []string{"L"}},
	} {
		path := filepath.Join(t.TempDir(), "p.gno")
		if err := os.WriteFile(path, []byte(c.src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) == 0 {
			t.Errorf("%s: nothing refused", name)
		}
		if strings.Join(tr.emitted, " ") != strings.Join(c.want, " ") {
			t.Errorf("%s: proved functions = %v, want %v", name, tr.emitted, c.want)
		}
	}
}

// TestRefusedInvariantIsNotAssumed: -partial proves the functions that remain,
// so an invariant this refuses must not be one of their premises.
func TestRefusedInvariantIsNotAssumed(t *testing.T) {
	for name, src := range map[string]string{
		"read here":               "package p\n\n// @ invariant X == 100\nvar X = 100\n\n// @ ensures res0 == 100\nfunc Get() int { return X }\n",
		"through a pure":          "package p\n\n// @ invariant x() == 100\nvar X = 100\n\n// @ pure\nfunc x() int { return X }\n\n// @ ensures res0 == 100\nfunc Get() int { return X }\n",
		"over a value init makes": "package p\n\n// @ invariant acc(G.X) && G.X == 100\nvar G = &T{X: 100}\n\ntype T struct{ X int }\n\n// @ requires true\nfunc Get() int { return 1 }\n",
		"of a type": "package p\n\nvar X = 100\n\ntype T struct{ n int }\n\n// @ pure\nfunc x() int { return X }\n\n// @ invariant T(t): t.n == x()\n\n" +
			"// @ ensures res0 == 100\nfunc (t *T) Get() int { return t.n }\n",
	} {
		vpr, errs := translateSrc(t, src)
		if !strings.Contains(strings.Join(errs, "\n"), "invariant") {
			t.Errorf("%s: the invariant is not refused: %v", name, errs)
		}
		if bad := selfCheck(vpr); len(bad) > 0 {
			t.Errorf("%s: the file without it is broken: %v", name, bad)
		}
		for _, line := range strings.Split(vpr, "\n") {
			if l := strings.TrimSpace(line); strings.HasPrefix(l, "requires ") && (strings.Contains(l, "== 100") || strings.Contains(l, "== x()")) {
				t.Errorf("%s: still assumed: %s", name, l)
			}
		}
	}
}
