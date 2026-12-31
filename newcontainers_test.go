package main

import (
	"go/types"
	"strings"
	"testing"
)

// TestResultWrapsReceiver: a method that puts its receiver in a new map, list,
// struct, array or function gives back what leads to it (FP-319), and one that
// gives a part of the receiver does not count as one.
func TestResultWrapsReceiver(t *testing.T) {
	const lib = `// PKGPATH: gno.land/p/demo/num
package num

type Box struct{ N int }
type K struct {
	b *Box
	m map[int]*Box
}
type W struct{ K *K }
type WW struct{ W W }
type M map[int]*K

func (k *K) PartBox() *Box          { return k.b }
func (k *K) PartSelf() *K           { return k }
func (k *K) PartMap() map[int]*Box  { return k.m }
func (k *K) PartVar() *Box          { b := k.b; return b }
func (k *K) MapLit() map[int]*K     { return map[int]*K{0: k} }
func (k *K) MapVar() map[int]*K     { m := map[int]*K{}; m[0] = k; return m }
func (k *K) MapNamed() M            { m := map[int]*K{0: k}; return M(m) }
func (k *K) MapKey() map[*K]int     { return map[*K]int{k: 1} }
func (k *K) MapPtr() *map[int]*K    { m := map[int]*K{0: k}; return &m }
func (k *K) MapOfW() map[int]W      { return map[int]W{0: {k}} }
func (k *K) MapOfP() map[int]*W     { return map[int]*W{0: {k}} }
func (k *K) List() []*K             { return []*K{k} }
func (k *K) ListApp() []*K          { var l []*K; return append(l, k) }
func (k *K) ListArr() []*K          { a := [1]*K{k}; return a[:] }
func (k *K) Struct() W              { return W{k} }
func (k *K) StructVar() W           { var w W; w.K = k; return w }
func (k *K) StructRes() (w W)       { w.K = k; return }
func (k *K) StructPtr() *W          { w := W{k}; return &w }
func (k *K) StructIn() W            { ww := WW{W{k}}; return ww.W }
func (k *K) StructInVar() W         { var ww WW; ww.W.K = k; return ww.W }
func (k *K) Array() [1]*K           { return [1]*K{k} }
func (k *K) Any() any               { return W{k} }
func (k *K) Help() W                { return wrap(k) }
func (k *K) Func() func() *K        { return func() *K { return k } }
func (k *K) Method() func() *Box    { return k.PartBox }

func wrap(k *K) W { return W{k} }
`
	_, tr := runTempRealms(t, map[string]string{"num.gno": lib, "w.gno": `// PKGPATH: gno.land/r/demo/w
package w

import "gno.land/p/demo/num"

func F() *num.K { return nil }
`}, "w.gno")
	var num *types.Package
	for _, p := range tr.ti.pkg.Imports() {
		if p.Path() == "gno.land/p/demo/num" {
			num = p
		}
	}
	if num == nil {
		t.Fatal("num is not imported")
	}
	k := num.Scope().Lookup("K").Type().(*types.Named)
	for i := range k.NumMethods() {
		m := k.Method(i)
		if got, want := tr.mayWrap(m, 0), !strings.HasPrefix(m.Name(), "Part"); got != want {
			t.Errorf("%s: mayWrap = %v, want %v", m.Name(), got, want)
		}
	}
}

// TestRouterHandlers: a page router makes the writer it hands to our handler,
// so the handler may write it.
func TestRouterHandlers(t *testing.T) {
	for name, body := range map[string]string{
		"kept": `var router = mux.NewRouter()

func init() { router.HandleFunc("", home) }

func Render(path string) string { return router.Render(path) }
`,
		"local": `func Render(path string) string {
	r := mux.NewRouter()
	r.HandleFunc("", home)
	return r.Render(path)
}
`,
		"literal": `func Render(path string) string {
	r := mux.NewRouter()
	r.HandleFunc("", func(res *mux.ResponseWriter, req *mux.Request) { res.Write("x") })
	return r.Render(path)
}
`,
	} {
		_, refused := translateSrc(t, `// PKGPATH: gno.land/r/demo/pages
package pages

import "gno.land/p/nt/mux/v0"

func home(res *mux.ResponseWriter, req *mux.Request) { res.Write("x") }

`+body)
		if len(refused) > 0 {
			t.Errorf("%s: %v", name, refused)
		}
	}
}

// TestCallbackToCallback: what one of our functions returns to a library, or
// stores for it, reaches the next one the library calls.
func TestCallbackToCallback(t *testing.T) {
	const lib = `// PKGPATH: gno.land/p/demo/num
package num

type Box struct{ N int }
type K struct {
	A *Box
	b *Box
}

func (k *K) Put(b *Box) { k.b = b }
func (k *K) Get() *Box  { return k.b }
func Set(b *Box)        { b.N = 7 }
func PutF(k *K, b *Box) { k.b = b }

func Chain(f func() *K, g func(*K))          { g(f()) }
func Part(f func() *K, g func(*Box))         { g(f().Get()) }
func Fill(f func(*K), g func(*Box))          { k := &K{}; f(k); g(k.Get()) }
func FillM(f func(map[int]*K), g func(*K))   { m := map[int]*K{}; f(m); g(m[0]) }
func Twice(f func(int, *K))                  { k := &K{}; f(0, k); f(1, k) }
`
	for name, call := range map[string]string{
		"Chain": `num.Chain(func() *num.K { return FROM.K }, func(k *num.K) { num.PutF(k, &num.Box{}) })`,
		"Part":  `num.Part(func() *num.K { k := &num.K{}; k.Put(FROM.B); return k }, func(b *num.Box) { num.Set(b) })`,
		"Fill":  `num.Fill(func(k *num.K) { k.Put(FROM.B) }, func(b *num.Box) { num.Set(b) })`,
		"FillM": `num.FillM(func(m map[int]*num.K) { m[0] = FROM.K }, func(k *num.K) { num.PutF(k, &num.Box{}) })`,
		"Twice": `num.Twice(func(i int, k *num.K) { if i == 0 { k.Put(FROM.B) } else { num.Set(k.Get()) } })`,
	} {
		_, tr := runTempRealms(t, map[string]string{"num.gno": lib, "oth.gno": `// PKGPATH: gno.land/r/demo/oth
package oth

import "gno.land/p/demo/num"

var B = &num.Box{N: 1}
var K = &num.K{A: B}
`, "w.gno": `// PKGPATH: gno.land/r/demo/w
package w

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

func F() { ` + strings.ReplaceAll(call, "FROM", "oth") + ` }
`}, "w.gno")
		if got := strings.Join(tr.refusals(), "\n"); !strings.Contains(got, "another realm's object") {
			t.Errorf("%s: another realm's object reaches the second callback unseen: %q", name, got)
		}
	}
}
