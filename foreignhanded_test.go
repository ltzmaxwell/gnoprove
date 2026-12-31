package main

import (
	"fmt"
	"strings"
	"testing"
)

const handedLib = `package num

type Box struct{ N int }

func (b *Box) Set() { b.N = 5 }

type Cell struct{ B *Box }

type K struct{ b *Box }

func NewK(b *Box) *K { return &K{b} }

func (k *K) Put(b *Box) { k.b = b }

func (k *K) Run() { k.b.N = 5 }

type R struct{ f func() *Box }

func NewR(f func() *Box) *R { return &R{f} }

func (r *R) Run() { r.f().N = 5 }

type A struct{ a any }

func NewA(a any) *A { return &A{a} }

func (a *A) Run() { a.a.(*Box).N = 5 }

type M struct{ m map[string]*Box }

func NewM(b *Box) *M { return &M{map[string]*Box{"a": b}} }

func (m *M) Run() { m.m["a"].N = 5 }

type Runner interface{ Run() }

type Putter interface{ Put(b *Box) }

func LendK(f func(k *K)) { k := &K{&Box{}}; f(k); k.Run() }

func LendPutter(f func(k Putter)) { k := &K{&Box{}}; f(k); k.Run() }

func LendCell(f func(k *Cell)) { c := &Cell{&Box{}}; f(c); c.B.N = 5 }

func LendMap(f func(k map[string]*Box)) { m := map[string]*Box{"a": &Box{}}; f(m); m["a"].N = 5 }

func LendAny(f func(k any)) { c := &Cell{&Box{}}; f(c); c.B.N = 5 }

type VisK interface{ Visit(k *K) }

func VisitK(v VisK) { k := &K{&Box{}}; v.Visit(k); k.Run() }

type VisPutter interface{ Visit(k Putter) }

func VisitPutter(v VisPutter) { k := &K{&Box{}}; v.Visit(k); k.Run() }

type VisCell interface{ Visit(k *Cell) }

func VisitCell(v VisCell) { c := &Cell{&Box{}}; v.Visit(c); c.B.N = 5 }

type VisMap interface{ Visit(k map[string]*Box) }

func VisitMap(v VisMap) { m := map[string]*Box{"a": &Box{}}; v.Visit(m); m["a"].N = 5 }

type VisAny interface{ Visit(k any) }

func VisitAny(v VisAny) { c := &Cell{&Box{}}; v.Visit(c); c.B.N = 5 }
`

// handedRealm translates a function of this body beside another realm's oth.B.
func handedRealm(t *testing.T, decls, body string) string {
	t.Helper()
	_, tr := runTempRealms(t, map[string]string{
		"p/gno.land/p/demo/num/gnomod.toml": "module = \"gno.land/p/demo/num\"\ngno = \"0.9\"\n",
		"p/gno.land/p/demo/num/num.gno":     handedLib,
		"oth.gno":                           "// PKGPATH: gno.land/r/demo/oth\npackage oth\n\nimport \"gno.land/p/demo/num\"\n\nvar B = &num.Box{N: 1}\n\nvar K = num.NewK(&num.Box{})\n\nfunc Look(a any) { println(a != nil) }\n",
		"w.gno": "// PKGPATH: gno.land/r/demo/handed\npackage handed\n\nimport (\n\t\"gno.land/p/demo/num\"\n\t\"gno.land/r/demo/oth\"\n)\n\nvar seen = oth.B != nil && num.NewK(nil) != nil\n\n" +
			decls + "\n\nfunc F(cur realm) {\n\t" + body + "\n}\n",
	}, "w.gno")
	return strings.Join(tr.errs, "\n")
}

// TestForeignObjectInWhatALibraryLends: a function of ours puts another realm's
// object in what a library lends it, however it names that, and the library
// writes there. The VM stops each of these; with a box of ours it stops none,
// though a Putter and a function are refused then too.
func TestForeignObjectInWhatALibraryLends(t *testing.T) {
	put := map[string][2]string{ // the lent type, and how a box goes in %s
		"K": {"*num.K", "%s.Put(BOX)"}, "Putter": {"num.Putter", "%s.Put(BOX)"}, "Cell": {"*num.Cell", "%s.B = BOX"},
		"Map": {"map[string]*num.Box", `%s["a"] = BOX`}, "Any": {"any", "%s.(*num.Cell).B = BOX"},
	}
	ways := map[string][2]string{
		"as it is": {"", "k"}, "a variable": {"z := k; ", "z"}, "a pointer": {"z := &k; ", "(*z)"}, "a list": {"z := []TYPE{k}; ", "z[0]"},
		"a struct": {"z := struct{ v TYPE }{k}; ", "z.v"}, "a function": {"z := func() TYPE { return k }; ", "z()"},
	}
	for kind, p := range put {
		for way, w := range ways {
			for _, box := range []string{"oth.B", "&num.Box{}"} {
				body := strings.NewReplacer("TYPE", p[0], "BOX", box).Replace(w[0] + fmt.Sprintf(p[1], w[1]))
				for _, c := range [][2]string{
					{"", "num.Lend" + kind + "(func(k " + p[0] + ") { " + body + " })"},
					{"type ow struct{}\n\nfunc (ow) Visit(k " + p[0] + ") { " + body + " }", "num.Visit" + kind + "(ow{})"},
				} {
					got := handedRealm(t, c[0], c[1])
					if box == "oth.B" && got == "" {
						t.Errorf("%s through %s is not refused: %s %s", kind, way, c[0], c[1])
					}
					if box != "oth.B" && kind != "Putter" && way != "a function" && strings.Contains(got, "another realm's object") {
						t.Errorf("%s through %s, a box of ours: %s", kind, way, got)
					}
				}
			}
		}
	}
}

// TestForeignObjectBehindAnInterface: the same write by a method called through
// an interface, on a library's object that holds another realm's.
func TestForeignObjectBehindAnInterface(t *testing.T) {
	calls := map[string][2]string{
		"no interface":          {"", "r := OBJ\n\tr.Run()"},
		"the library's":         {"", "var i num.Runner = OBJ\n\ti.Run()"},
		"one of ours":           {"type own interface{ Run() }", "var i own = OBJ\n\ti.Run()"},
		"handed out before":     {"", "r := OBJ\n\toth.Look(r)\n\tvar i num.Runner = r\n\ti.Run()"},
		"a global handed out":   {"var g num.Runner", "g = OBJ\n\toth.Look(g)\n\tg.Run()"},
		"through a pointer":     {"", "var i num.Runner = OBJ\n\tp := &i\n\t(*p).Run()"},
		"from a list":           {"", "z := []num.Runner{OBJ}\n\tz[0].Run()"},
		"from an any":           {"", "var a any = OBJ\n\ta.(num.Runner).Run()"},
		"in a function of ours": {"func run(i num.Runner) { i.Run() }", "run(OBJ)"},
	}
	for _, obj := range []string{"num.NewK(BOX)", "num.NewR(func() *num.Box { return BOX })", "num.NewA(BOX)", "num.NewM(BOX)"} {
		for how, c := range calls {
			if got := handedRealm(t, c[0], strings.ReplaceAll(c[1], "OBJ", strings.ReplaceAll(obj, "BOX", "oth.B"))); got == "" {
				t.Errorf("%s, %s: not refused", obj, how)
			}
		}
	}
	const theirs = "var i num.Runner = oth.K\n\ti.Run()"
	if got := handedRealm(t, "", "b := &num.Box{}\n\toth.K.Put(b)\n\t"+theirs); !strings.Contains(got, "another realm's object") {
		t.Errorf("theirs, with ours put in: %q", got)
	}
	if got := handedRealm(t, "", theirs); strings.Contains(got, "another realm's object") {
		t.Errorf("theirs as it was: %s", got)
	}
}
