package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Whether the VM panics on each call was checked by running it (FP-56).
func TestWhoWritesFixedState(t *testing.T) {
	const panics, runs = true, false
	// The realm's own code keeps the fixed reference, then hands it on.
	cases := map[string]bool{
		`b := box.Get(); b.Set1()`:                                      panics,
		`f := box.Get().Set1; box.Run(f)`:                               panics,
		`b := box.Get(); box.Run(b.Set1)`:                               panics,
		`o := &own{box.Get()}; box.Run(o.run)`:                          panics,
		`a := box.Get(); b := &box.Box{}; _ = box.Read(a); box.SetV(b)`: runs,
		`v := *box.Get(); v.V = 3; box.SetV(&v)`:                        runs,
		`h := box.Holder{B: &box.Box{}}; box.SetH(h)`:                   runs,
		`o := &own{&box.Box{}}; box.Run(o.run)`:                         runs,
		`b := &box.Box{}; box.SetV(b)`:                                  runs,
		`b := box.Get(); _ = box.Read(b)`:                               runs,
		`n := 0; box.Run(func() { n++ })`:                               runs,
		`b := box.Get(); box.Run(func() { b.Set1() })`:                  panics,
		`box.SetV(get())`:                                               panics,
		`var i any = box.Get(); box.SetAny(i)`:                          panics,
		`var h box.Holder; h.B = box.Get(); box.SetH(h)`:                panics,
		`h := box.Holder{B: box.Get()}; box.SetH(h)`:                    panics,
		`m := map[string]*box.Box{"a": box.Get()}; box.SetV(m["a"])`:    panics,
		`kept = box.Get(); box.SetV(kept)`:                              panics,
		`h := &box.Holder{}; h.B = box.Get(); box.SetHP(h)`:             panics,
		`s := []*box.Box{box.Get()}; box.SetAll(s)`:                     panics,
		`b := box.Get(); box.SetV(b)`:                                   panics,
		`h := &box.Holder{}; box.Put(h); box.SetHP(h)`:                  panics,
		`var h box.Holder; box.Put(&h); box.SetV(h.B)`:                  panics,
	}
	inLib := func(want bool, names string) {
		for _, n := range strings.Fields(names) {
			cases["lib."+n+"()"] = want
		}
	}
	inLib(panics, `Control GetWrite GetLocal AddrLocal FieldStore MapStore SliceStore MethodVal MethodValDep DepMethod
		IfaceDep Callback DepId SortIt SelfWrite Closure RangeMap FuncTable VarFunc ViaPtrPtr ViaOut HolderMeth
		SwapSort Defer ValRecv AppendCap TypeSw TypeOk TwoRes NamedRes Alias2 Variadic FwdMulti RetClosure
		IncCount LoopAlias EmbLit EmbNew EmbNewM IembNew LitHolder`)
	inLib(runs, `ReadOnly Fresh ShadowOK ReadLocalOK ErrOK EmbOK SwapOK`)

	files := map[string]string{}
	for _, n := range []string{"lib.gno", "dep.gno", "box.gno"} {
		b, err := os.ReadFile("testdata/whowrites/" + n)
		if err != nil {
			t.Fatal(err)
		}
		files[n] = string(b)
	}
	for body, want := range cases {
		src := "// PKGPATH: gno.land/r/whowrites/call\npackage call\n\n"
		if strings.HasPrefix(body, "lib.") {
			src += "import \"gno.land/p/whowrites/lib\"\n"
		} else {
			src += `import "gno.land/p/whowrites/box"

var kept *box.Box

type own struct{ b *box.Box }

func (o *own) run() { box.SetV(o.b) }

func get() *box.Box { return box.Get() }
`
		}
		files["call.gno"] = src + "\nfunc Do(cur realm) { " + body + " }\n"
		_, tr := runTempRealms(t, files, "call.gno")
		errs := strings.Join(tr.errs, "\n")
		if got := strings.Contains(errs, "writes the frozen state"); got != want {
			t.Errorf("%s: refused = %v, want %v: %s", body, got, want, errs)
		}
	}
}

const callbackLib = `// PKGPATH: gno.land/p/demo/lib
package lib

type Box struct{ V int }
type Hook struct{ F func(*Box) }
type Seer interface{ See(*Box) }
type Reg struct{ hooks []func(*Box) }

var G = &Box{V: 1}

func Each(f func(*Box))         { f(G) }
func EachH(h Hook)              { h.F(G) }
func EachS(h []Hook)            { h[0].F(G) }
func EachI(s Seer)              { s.See(G) }
func Two(n int, r *Reg)         { r.Run() }
func Maybe(f func(*Box), b bool) {
	if b {
		f = func(*Box) {}
	}
	f(G)
}
func MaybeR(r *Reg, b bool) {
	for _, h := range r.hooks {
		if b {
			h = func(*Box) {}
		}
		h(G)
	}
}
func (r *Reg) Add(f func(*Box)) { r.hooks = append(r.hooks, f) }
func (r *Reg) Len() int         { return len(r.hooks) }
func (b *Box) Show(f func(*Box)) { f(b) }
func (b *Box) ShowI(s Seer)      { s.See(b) }
func (r *Reg) Run() {
	for _, h := range r.hooks {
		h(G)
	}
}
`

// A caller may hand over a function no checked package holds, inside a struct,
// a slice or a receiver. A harmless known function beside it settles nothing.
func TestUnknownCallbackWritesFixedState(t *testing.T) {
	for _, c := range []struct {
		src    string
		writes bool
	}{
		{"func Do(cur realm, f func(*lib.Box)) { lib.Each(f) }", true},
		{"func Do(cur realm, h lib.Hook) { lib.EachH(h) }", true},
		{"func Do(cur realm, h []lib.Hook) { lib.EachS(h) }", true},
		{"func Do(cur realm, s lib.Seer) { lib.EachI(s) }", true},
		{"func Do(cur realm, r *lib.Reg) { r.Run() }", true},
		{"func Do(cur realm, r *lib.Reg) { defer r.Run() }", true},
		{"type R struct{ *lib.Reg }\n\nfunc Do(cur realm, r R) { r.Run() }", true},
		{"func two(r *lib.Reg) (int, *lib.Reg) { return 1, r }\n\nfunc Do(cur realm, r *lib.Reg) { lib.Two(two(r)) }", true},
		{"func Do(cur realm, r *lib.Reg, f func(*lib.Box)) { lib.Maybe(f, false) }", true},
		{"func Do(cur realm, r *lib.Reg) { lib.MaybeR(r, false) }", true},
		{"func Do(cur realm) { lib.Each(func(b *lib.Box) { _ = b.V }) }", false},
		{"func Do(cur realm, r *lib.Reg) int { return r.Len() }", false},
	} {
		_, tr := runTempRealms(t, map[string]string{"lib.gno": callbackLib, "call.gno": `// PKGPATH: gno.land/r/demo/call
package call

import "gno.land/p/demo/lib"

type quiet struct{}

func (quiet) See(b *lib.Box) {}

func Quiet(cur realm) {
	lib.Each(func(b *lib.Box) { _ = b.V })
	var s lib.Seer = quiet{}
	s.See(&lib.Box{})
}

` + c.src + "\n"}, "call.gno")
		if got := strings.Contains(strings.Join(tr.errs, "\n"), "writes the frozen state"); got != c.writes {
			t.Errorf("%s\nwrites = %v, want %v: %q", c.src, got, c.writes, tr.errs)
		}
	}
}

// Another realm may run a function anyone registered with it, so its known
// functions are not all of them: the box passed must be that realm's to write.
func TestForeignRealmRunsUnknownCallback(t *testing.T) {
	for _, c := range []struct {
		src    string
		writes bool
	}{
		{"var cb = func(b *lib.Box) {}\n\nfunc Set(cur realm, f func(*lib.Box)) { cb = f }\n\nfunc Take(cur realm, b *lib.Box) { cb(b) }", true},
		{"type quiet struct{}\n\nfunc (quiet) See(b *lib.Box) {}\n\nvar s lib.Seer = quiet{}\n\nfunc Set(cur realm, x lib.Seer) { s = x }\n\nfunc Take(cur realm, b *lib.Box) { s.See(b) }", true},
		{"var cb = func(b *lib.Box) {}\n\nfunc Set(cur realm, f func(*lib.Box)) { cb = f }\n\nfunc Take(cur realm, b *lib.Box) { b.Show(cb) }", true},
		{"type quiet struct{}\n\nfunc (quiet) See(b *lib.Box) {}\n\nvar s lib.Seer = quiet{}\n\nfunc Set(cur realm, x lib.Seer) { s = x }\n\nfunc Take(cur realm, b *lib.Box) { b.ShowI(s) }", true},
		{"func quiet(b *lib.Box) int { return b.V }\n\nfunc Take(cur realm, b *lib.Box) { quiet(b) }", false},
	} {
		out, _ := runTempRealms(t, map[string]string{"lib.gno": callbackLib,
			"r.gno": "// PKGPATH: gno.land/r/demo/r\npackage r\n\nimport \"gno.land/p/demo/lib\"\n\n" + c.src + "\n",
			"call.gno": `// PKGPATH: gno.land/r/demo/call
package call

import (
	"gno.land/p/demo/lib"
	"gno.land/r/demo/r"
)

func Do(cur realm) {
	b := &lib.Box{V: 1}
	r.Take(cross(cur), b)
}
`}, "call.gno")
		_, body, _ := strings.Cut(out, "method Do(")
		if got := strings.Contains(body, "write check:"); got != c.writes {
			t.Errorf("%s\nguarded = %v, want %v:\n%s", c.src, got, c.writes, body)
		}
	}
}

const errorLib = `// PKGPATH: gno.land/p/demo/lib
package lib

import "errors"

type Code struct{ N int }

func (c *Code) Error() string { return "code" }

type Counter struct{ n int }

func (c *Counter) String() string { c.n++; return "n" }

var (
	ErrPlain       = errors.New("plain")
	ErrCode  error = &Code{1}
	ErrReset       = errors.New("reset")
	ErrAddr        = errors.New("addr")
	ErrLate        = errors.New("late")
	late           = &Code{1}
)

func init() { ErrLate = late }

func Show(v any) {
	if s, ok := v.(interface{ String() string }); ok {
		s.String()
	}
}
func Bump(err error) {
	if c, ok := err.(*Code); ok {
		c.N++
	}
}
func ShowPlain() { Show(ErrPlain) }
func BumpPlain() { Bump(ErrPlain) }
func BumpCode()  { Bump(ErrCode) }
func Reset()   { ErrReset = nil }
func ViaAddr() { p := &ErrAddr; *p = nil }
`

// An errors.New value has nothing to write through, so passing one on is fine;
// an error of another type, or assigning the variable, is not. Checked on the VM.
func TestFixedErrorValues(t *testing.T) {
	for _, c := range []struct {
		call   string
		writes bool
	}{
		{"lib.ShowPlain()", false},
		{"lib.BumpPlain()", false},
		{"lib.Show(&lib.Counter{})", false},
		{"lib.BumpCode()", true},
		{"lib.Bump(lib.ErrCode)", true},
		{"lib.Bump(lib.ErrLate)", true},
		{"lib.Reset()", true},
		{"lib.ViaAddr()", true},
	} {
		_, tr := runTempRealms(t, map[string]string{"lib.gno": errorLib, "call.gno": `// PKGPATH: gno.land/r/demo/call
package call

import "gno.land/p/demo/lib"

func Do(cur realm) { ` + c.call + ` }
`}, "call.gno")
		if got := strings.Contains(strings.Join(tr.errs, "\n"), "writes the frozen state"); got != c.writes {
			t.Errorf("%s: writes = %v, want %v: %q", c.call, got, c.writes, tr.errs)
		}
	}
}

// A library method runs as the owner of the object it is called on; all other
// code of the realm runs as the realm. Whether the VM panics was checked by
// running each (testdata/whowrites/owner_realm.gno).
func TestForeignRealmWritesAsOwner(t *testing.T) {
	files := map[string]string{}
	for _, n := range []string{"owner_box.gno", "owner_realm.gno"} {
		b, err := os.ReadFile("testdata/whowrites/" + n)
		if err != nil {
			t.Fatal(err)
		}
		files[n] = string(b)
	}
	guarded := map[string]bool{}
	call := `// PKGPATH: gno.land/r/demo/tiercall
package tiercall

import (
	"gno.land/p/demo/ebox"
	"gno.land/r/demo/tiers"
)

var mine = &ebox.Box{}

var multi = &ebox.Multi{B: mine, N: &ebox.Node{mine}}
`
	add := func(name, arg string, want bool) {
		guarded[name] = want
		call += "\nfunc Do" + name + "(cur realm) { tiers." + name + "(" + arg + ") }\n"
	}
	for _, m := range regexp.MustCompile(`(?m)^func ([A-Z]\w*)\(\w+ \*ebox\.(Box|Multi)\) +\{`).FindAllStringSubmatch(files["owner_realm.gno"], -1) {
		arg := "mine"
		if m[2] == "Multi" {
			arg = "multi"
		}
		add(m[1], arg, !strings.HasPrefix(m[1], "OK"))
	}
	for _, n := range []string{"EmbOK", "EmbDefer", "EmbFn"} {
		guarded[n] = n == "EmbFn"
		call += "\nfunc Do" + n + "(cur realm) { tiers.Wrap(mine)." + n + "() }\n"
	}
	if len(guarded) != 40 {
		t.Fatalf("%d shapes, want 40", len(guarded))
	}
	files["call.gno"] = call
	out, tr := runTempRealms(t, files, "call.gno")
	for name, want := range guarded {
		_, body, ok := strings.Cut(out, "method Do"+name+"(")
		body, _, _ = strings.Cut(body, "\nmethod ")
		if got := strings.Contains(body, "write check:"); !ok || got != want {
			t.Errorf("%s: found = %v, guarded = %v, want %v: %q", name, ok, got, want, tr.errs)
		}
	}
}

// A library method runs as its receiver's owner and may write only what that
// realm owns, however deep. One realm per shape: the check must not need the
// rest of a file (testdata/whowrites/mixed_call.gno).
func TestLibraryMethodMixedOwners(t *testing.T) {
	read := func(n string) string {
		b, err := os.ReadFile("testdata/whowrites/" + n)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	files := map[string]string{}
	for _, n := range []string{"mixed_lib.gno", "mixed_boxes.gno", "mixed_other.gno"} {
		files[n] = read(n)
	}
	call := read("mixed_call.gno")
	vars := regexp.MustCompile(`(?m)^var (\w+) .*$`).FindAllStringSubmatch(call, -1)
	gets := regexp.MustCompile(`(?m)^func (Get\w+)\(\).*$`).FindAllStringSubmatch(call, -1)
	shapes := regexp.MustCompile(`(?m)^func ([PR]\d+)\(cur realm\).*$`).FindAllStringSubmatch(call, -1)
	if len(shapes) != 86 {
		t.Fatalf("%d shapes, want 86", len(shapes))
	}
	// Who owns the inner object is not known here, so the check is asked too.
	cautious := " R16 R21 R40 R41 R51 R53 "
	for _, s := range shapes {
		body := s[0] + "\n"
		for _, l := range append(gets, vars...) {
			if regexp.MustCompile(`(^|[^\w.])` + l[1] + `\b`).MatchString(body) {
				body += l[0] + "\n"
			}
		}
		src := "// PKGPATH: gno.land/r/demo/mixed\npackage mixed\n\nimport (\n"
		for _, p := range []string{"gno.land/p/demo/hold", "gno.land/r/demo/boxes", "gno.land/r/demo/other"} {
			if strings.Contains(body, p[strings.LastIndex(p, "/")+1:]+".") {
				src += "\t\"" + p + "\"\n"
			}
		}
		files["call.gno"] = src + ")\n\n" + body
		out, tr := runTempRealms(t, files, "call.gno")
		var checks []string
		for _, l := range strings.Split(out, "\n") {
			if strings.Contains(l, "// write check:") {
				checks = append(checks, l)
			}
		}
		want := s[1][0] == 'P' || strings.Contains(cautious, " "+s[1]+" ")
		if got := len(checks) > 0 || len(tr.errs) > 0; got != want {
			t.Errorf("%s: checked = %v, want %v: %q", s[0], got, want, tr.errs)
		}
		// "If it can be read, it is mine" says nothing about what cannot be read.
		if all := strings.Join(checks, "\n"); strings.Contains(all, "> none ==>") {
			t.Errorf("%s: a check gives up on what it cannot read:\n%s", s[0], all)
		}
	}
}

// A call owes the check when the library writes or converts the object it is
// handed, not when it reads it, stores it, or lets the object write itself
// (testdata/whowrites/thru_call.gno).
func TestLibraryWritesArgument(t *testing.T) {
	checkShapes(t, "thru", 43)
}

// checkShapes translates each P* and R* of <name>_call.gno alone: a P* must
// get a write check or a refusal, an R* neither, but for a check on an object
// made on the spot.
func checkShapes(t *testing.T, name string, count int) {
	files := map[string]string{}
	for _, n := range []string{"_lib.gno", "_other.gno", "_call.gno"} {
		b, err := os.ReadFile("testdata/whowrites/" + name + n)
		if err != nil {
			t.Fatal(err)
		}
		files[n] = string(b)
	}
	shapes := regexp.MustCompile(`(?m)^func ([PR]\d+)\(cur realm\).*\n`).FindAllStringSubmatch(files["_call.gno"], -1)
	if len(shapes) != count {
		t.Fatalf("%d shapes, want %d", len(shapes), count)
	}
	head, _, _ := strings.Cut(files["_call.gno"], "// Run on the VM")
	for _, s := range shapes {
		files["_call.gno"] = head + s[0]
		if !strings.Contains(s[0], "other.") {
			files["_call.gno"] = strings.Replace(head, "\t\"gno.land/r/demo/other\"\n", "", 1) + s[0]
		}
		out, tr := runTempRealms(t, files, "_call.gno")
		// R7 and R11 reach a pointer conversion to another type, refused for that alone.
		errs := slices.DeleteFunc(tr.errs, func(e string) bool { return strings.Contains(e, "may run the conversion to (*Twin)") })
		for _, m := range regexp.MustCompile(`inhale (rlm\(tmp\d+\) == 1)\n`).FindAllStringSubmatch(out, -1) {
			out = strings.ReplaceAll(out, "assert "+m[1]+" // write check:", "")
		}
		if got, want := strings.Contains(out, "// write check:") || len(errs) > 0, s[1][0] == 'P'; got != want {
			t.Errorf("%s: checked = %v, want %v: %q", s[0], got, want, tr.errs)
		}
	}
}

// A package no root holds is reported where only a package variable's initial
// value uses it: who owns that value would be unknown, and nothing would say so.
func TestMissingImportInPackageVariable(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(root+"/examples/gno.land", 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GNOROOT", root)
	for _, init := range []string{"nowhere.Get()", "&own{B: nowhere.Get()}", "[]any{nowhere.V}", "func() any { return nowhere.Get() }"} {
		_, tr := runTempRealms(t, map[string]string{"call.gno": `// PKGPATH: gno.land/r/demo/lost
package lost

import "gno.land/r/demo/nowhere"

type own struct{ B any }

var kept = ` + init + `

func Do(cur realm) {}
`}, "call.gno")
		if errs := strings.Join(tr.errs, "\n"); !strings.Contains(errs, "import gno.land/r/demo/nowhere not found") {
			t.Errorf("%s: not reported: %q", init, tr.errs)
		}
	}
}
