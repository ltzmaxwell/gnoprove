package main

import (
	"strings"
	"testing"
)

// TestFunctionValueWrites: a write of another realm's box is seen when the
// function is called through a variable, and a literal that a library keeps
// may write no box at all, since the VM runs it as the library. Rows named OK are the
// only ones neither refused nor checked; the VM runs each of those.
func TestFunctionValueWrites(t *testing.T) {
	const hold = `package hold

type Box struct{ V int }

type Clearer interface{ Wipe(b *Box) }
type W struct{}

func (W) Wipe(b *Box) { b.V = 0 }
func (b *Box) Clear() { b.V = 0 }
func Clear(b *Box) { b.V = 0 }
func Read(b *Box) int { return b.V }
func Two(b *Box) (int, error) { b.V = 0; return 1, nil }
func Maker() func(*Box) { return func(b *Box) { b.V = 0 } }
func Apply(f func(*Box), b *Box) { f(b) }
func Many(bs ...*Box) { for _, b := range bs { b.V = 0 } }
func Sl(s []int) { s[0] = 9 }

func Do(b *Box) { VClear(b) }
func DoTable(b *Box) { Table.F(b) }
func DoLit(b *Box) { f := func(b *Box) { b.V = 0 }; f(b) }
func Each(n int, f func(int)) { for i := 0; i < n; i++ { f(i) } }
func DoSpot(b *Box) { Each(1, func(i int) { b.V = i }) }
func DoNow(b *Box) { func() { b.V = 0 }() }
func set(f func(*Box)) { bySet = f }
func pass(f func(*Box)) func(*Box) { return f }
type ops1 struct{ f func(*Box) }
func pack(f func(*Box)) *ops1 { return &ops1{f} }
func New() *Box { return &Box{V: 1} }
func (b *Box) ByVar() { VClear(b) }

var VMeth = func(b *Box) { b.Clear() }

type Do2 struct{}

func (Do2) Wipe(b *Box) { VClear(b) }

var byInit func(*Box)

func init() { byInit = func(b *Box) { b.V = 0 } }

var bySet func(*Box)

func init() { set(func(b *Box) { b.V = 0 }) }
func DoSet(b *Box) { bySet(b) }

var byPass = pass(func(b *Box) { b.V = 0 })
func DoPass(b *Box) { byPass(b) }

var byPack = pack(func(b *Box) { b.V = 0 })
func DoPack(b *Box) { byPack.f(b) }
func DoInit(b *Box) { byInit(b) }

var VMade = Maker()
var VClear = func(b *Box) { b.V = 0 }
var VRead = func(b *Box) int { return b.V }

type Ops struct{ F func(*Box) }

var Table = Ops{F: Clear}
`
	const boxes = `// PKGPATH: gno.land/r/demo/boxes
package boxes

import "gno.land/p/demo/hold"

var box = &hold.Box{V: 1}
var sl = []int{1, 2}

func Get() *hold.Box { return box }
func Sl() []int { return sl }

var RClear = func(b *hold.Box) { b.V = 0 }

func Mut(b *hold.Box) { b.V = 0 }
func Spot(b *hold.Box) { hold.Each(1, func(i int) { b.V = i }) }
func Mut2(b *hold.Box) { RClear(b) }

func GetClear() func(*hold.Box) { return RClear }
`
	for name, c := range map[string]struct{ decl, body string }{
		`var`:    {`var f = hold.Clear`, `f(boxes.Get())`},
		`libvar`: {"", `hold.VClear(boxes.Get())`},
		`local`: {"", `f := hold.Clear
	f(boxes.Get())`},
		`localvar`: {"", `f := hold.VClear
	f(boxes.Get())`},
		`maker`: {"", `hold.Maker()(boxes.Get())`},
		`makerlocal`: {"", `f := hold.Maker()
	f(boxes.Get())`},
		`field`: {`type ops struct{ f func(*hold.Box) }
var o = ops{f: hold.Clear}`, `o.f(boxes.Get())`},
		`libfield`: {"", `hold.Table.F(boxes.Get())`},
		`elem`:     {`var fs = []func(*hold.Box){hold.Clear}`, `fs[0](boxes.Get())`},
		`map`:      {`var fs = map[string]func(*hold.Box){"a": hold.Clear}`, `fs["a"](boxes.Get())`},
		`param`:    {`func run(f func(*hold.Box)) { f(boxes.Get()) }`, `run(hold.Clear)`},
		`paramown`: {`func run(f func(*hold.Box), b *hold.Box) { f(b) }`, `run(hold.Clear, boxes.Get())`},
		`apply`:    {"", `hold.Apply(hold.Clear, boxes.Get())`},
		`defer`:    {`var f = hold.Clear`, `defer f(boxes.Get())`},
		`deferlib`: {"", `defer hold.VClear(boxes.Get())`},
		`tuple`: {`var f = hold.Two`, `a, _ := f(boxes.Get())
	_ = a`},
		`variadic`: {`var f = hold.Many`, `f(boxes.Get())`},
		`spread`:   {`var f = hold.Many`, `f([]*hold.Box{boxes.Get()}...)`},
		`nested`: {`var f = hold.Many
type T struct{ b *hold.Box }`, `t := T{b: boxes.Get()}
	f(t.b)`},
		`mexpr`:     {`var f = (*hold.Box).Clear`, `f(boxes.Get())`},
		`mexprcall`: {"", `(*hold.Box).Clear(boxes.Get())`},
		`mval`: {"", `f := boxes.Get().Clear
	f()`},
		`mvalarg`: {`var f = hold.W{}.Wipe`, `f(boxes.Get())`},
		`iface`:   {`var c hold.Clearer = hold.W{}`, `c.Wipe(boxes.Get())`},
		`own`:     {`var f = func(b *hold.Box) { b.V = 0 }`, `f(boxes.Get())`},
		`owndecl`: {`func clr(b *hold.Box) { b.V = 0 }
var f = clr`, `f(boxes.Get())`},
		`iife`: {"", `func(b *hold.Box) { b.V = 0 }(boxes.Get())`},
		`iifecap`: {"", `b := boxes.Get()
	func() { b.V = 0 }()`},
		`wraplib`: {"", `b := boxes.Get()
	func() { hold.Clear(b) }()`},
		`slice`:  {`var f = hold.Sl`, `f(boxes.Sl())`},
		`assert`: {`var a any = hold.Clear`, `a.(func(*hold.Box))(boxes.Get())`},
		`ownbox`: {`var f = hold.Clear
var mine = &hold.Box{V: 1}`, `f(mine)`},
		`freshbox`:       {`var f = hold.Clear`, `f(&hold.Box{V: 1})`},
		`libown`:         {`var mine = &hold.Box{V: 1}`, `hold.VClear(mine)`},
		`OKspot_own`:     {`var mine = &hold.Box{V: 1}`, `hold.DoSpot(mine)`},
		`OKnow_own`:      {`var mine = &hold.Box{V: 1}`, `hold.DoNow(mine)`},
		`v_spot_theirs`:  {"", `hold.DoSpot(boxes.Get())`},
		`v_set_own`:      {`var mine = &hold.Box{V: 1}`, `hold.DoSet(mine)`},
		`v_pass_own`:     {`var mine = &hold.Box{V: 1}`, `hold.DoPass(mine)`},
		`v_pack_own`:     {`var mine = &hold.Box{V: 1}`, `hold.DoPack(mine)`},
		`v_realmspot_own`: {`var mine = &hold.Box{V: 1}
var _ = hold.Clear`, `boxes.Spot(mine)`},
		`OKread`:         {`var f = hold.Read`, `_ = f(boxes.Get())`},
		`OKlibread`:      {"", `_ = hold.VRead(boxes.Get())`},
		`v_libfield_own`: {`var mine = &hold.Box{V: 1}`, `hold.Table.F(mine)`},
		`v_made_own`:     {`var mine = &hold.Box{V: 1}`, `hold.VMade(mine)`},
		`v_makervar_own`: {`var mine = &hold.Box{V: 1}
var f = hold.Maker()`, `f(mine)`},
		`v_makerlocal_own`: {`var mine = &hold.Box{V: 1}`, `f := hold.Maker()
	f(mine)`},
		`v_var_own`: {`var mine = &hold.Box{V: 1}
var f = hold.VClear`, `f(mine)`},
		`v_do_own`:      {`var mine = &hold.Box{V: 1}`, `hold.Do(mine)`},
		`v_dotable_own`: {`var mine = &hold.Box{V: 1}`, `hold.DoTable(mine)`},
		`v_dolit_own`:   {`var mine = &hold.Box{V: 1}`, `hold.DoLit(mine)`},
		`v_doinit_own`:  {`var mine = &hold.Box{V: 1}`, `hold.DoInit(mine)`},
		`v_byvar_own`:   {`var mine = &hold.Box{V: 1}`, `mine.ByVar()`},
		`v_meth_own`:    {`var mine = &hold.Box{V: 1}`, `hold.VMeth(mine)`},
		`v_meth_fresh`:  {"", `hold.VMeth(&hold.Box{V: 1})`},
		`v_iface_own`: {`var mine = &hold.Box{V: 1}
var c hold.Clearer = hold.Do2{}`, `c.Wipe(mine)`},
		`v_realmfn_own`: {`var mine = &hold.Box{V: 1}
var _ = hold.Clear`, `boxes.Mut(mine)`},
		`v_realmfn2_own`: {`var mine = &hold.Box{V: 1}
var _ = hold.Clear`, `boxes.Mut2(mine)`},
		`v_ownlit_calls_kept`: {`var mine = &hold.Box{V: 1}
var f = func(b *hold.Box) { hold.VClear(b) }`, `f(mine)`},
		`OKownlit`: {`var mine = &hold.Box{V: 1}
var f = func(b *hold.Box) { b.V = 0 }`, `f(mine)`},
		`v_do_fresh`:     {"", `hold.Do(&hold.Box{V: 1})`},
		`v_vclear_fresh`: {"", `hold.VClear(&hold.Box{V: 1})`},
		`v_do_boxed`: {`type T struct{ b hold.Box }
var mine T`, `hold.Do(&mine.b)`},
		`v_rclear_own`: {`var mine = &hold.Box{V: 1}
var _ = hold.Clear`, `boxes.RClear(mine)`},
		`v_getclear_own`: {`var mine = &hold.Box{V: 1}`, `f := boxes.GetClear()
	f(mine)`},
		`v_getclear_theirs`: {`var _ = hold.Clear`, `f := boxes.GetClear()
	f(boxes.Get())`},
		`v_vclear_theirs`: {"", `hold.VClear(boxes.Get())`},
		`v_deferdecl`:     {"", `defer hold.Clear(boxes.Get())`},
		`OKcopy`:          {`var f = func(b hold.Box) { b.V = 0 }`, `f(*boxes.Get())`},
	} {
		imports := ""
		for _, p := range []string{"p/demo/hold", "r/demo/boxes"} {
			if strings.Contains(c.decl+c.body, p[len("p/demo/"):]+".") {
				imports += "\t\"gno.land/" + p + "\"\n"
			}
		}
		vpr, tr := runTempRealms(t, map[string]string{
			"boxes.gno":                          boxes,
			"w.gno":                              "// PKGPATH: gno.land/r/demo/w\npackage w\n\nimport (\n" + imports + ")\n\n" + c.decl + "\n\nfunc Set(cur realm) {\n\t" + c.body + "\n}\n",
			"p/gno.land/p/demo/hold/hold.gno":    hold,
			"p/gno.land/p/demo/hold/gnomod.toml": "module = \"gno.land/p/demo/hold\"\ngno = \"0.9\"\n",
		}, "w.gno")
		why := strings.Join(tr.refusals(), "\n")
		got := why != "" || strings.Contains(vpr, "// write check:") || strings.Contains(vpr, "// inferred: owned(b)")
		if want := !strings.HasPrefix(name, "OK"); got != want {
			t.Errorf("%s: caught %v, want %v: %s", name, got, want, why)
		}
	}
}
