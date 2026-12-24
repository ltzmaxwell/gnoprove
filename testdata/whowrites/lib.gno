// PKGPATH: gno.land/p/whowrites/lib
package lib

import (
	"sort"

	"gno.land/p/whowrites/dep"
)

type Box struct {
	V    int
	Next *Box
}

func (b *Box) Set(v int) { b.V = v }
func (b *Box) Self() *Box { return b }

type Setter interface{ Set(int) }

var (
	G     = &Box{V: 1}
	C     = &dep.Cell{V: 1}
	S     = []int{3, 1, 2}
	M     = map[string]*Box{"a": G}
	I     Setter = C
	Val   Box
	Count int
)

func get() *Box  { return G }
func addr() *int { return &Count }

type holder struct{ b *Box }

func Control()    { G.V = 2 }
func GetWrite()   { get().V = 2 }
func GetLocal()   { b := get(); b.V = 2 }
func AddrLocal()  { p := addr(); *p = 2 }
func FieldStore() { h := &holder{}; h.b = G; h.b.V = 2 }
func MapStore()   { m := map[string]*Box{}; m["a"] = G; m["a"].V = 2 }
func SliceStore() { s := make([]*Box, 1); s[0] = G; s[0].V = 2 }
func MethodVal()  { f := G.Set; f(2) }
func MethodValDep() { f := C.Set; f(2) }
func DepMethod()  { C.Set(2) }
func IfaceDep()   { I.Set(2) }
func Callback()   { dep.Apply(C, func(c *dep.Cell) { c.V = 2 }) }
func DepId()      { dep.Id(C).V = 2 }
func SortIt()     { sort.Ints(S) }
func SelfWrite()  { get().Self().V = 2 }
func Closure()    { b := get(); func() { b.V = 2 }() }
func RangeMap()   { for _, b := range M { b.V = 2 } }
func FuncTable()  { fs := []func(*Box){func(b *Box) { b.V = 2 }}; fs[0](G) }
func VarFunc()    { var f func(*Box); f = put; f(G) }
func put(b *Box)  { b.V = 2 }
func ViaPtrPtr()  { b := G; pp := &b; (*pp).V = 2 }
func ViaOut()     { var b *Box; fill(&b); b.V = 2 }
func fill(p **Box) { *p = G }
func NewHolder() *holder { return &holder{b: G} }
func (h *holder) poke()  { h.b.V = 2 }
func HolderMeth() { NewHolder().poke() }
func SwapSort()   { S[0], S[1] = S[1], S[0] }
func Defer()      { defer put(get()) }

type T struct{ b *Box }

func MkT() T        { return T{G} }
func (t T) Poke()   { t.b.V = 2 }
func ValRecv()      { MkT().Poke() }
func AppendCap()    { s := append(S[:0], 9); _ = s }
func ReadOnly() int { return get().V + len(S) + Count }
func Fresh() int    { b := &Box{}; b.V = 2; b.Set(3); c := &dep.Cell{}; c.Set(4); return b.V + c.V }

func TypeSw()     { var i any = G; switch x := i.(type) { case *Box: x.V = 2 } }
func TypeOk()     { var i any = G; if x, ok := i.(*Box); ok { x.V = 2 } }
func Two() (int, *Box) { return 1, G }
func TwoRes()     { _, b := Two(); b.V = 2 }
func Named() (b *Box) { b = G; return }
func NamedRes()   { Named().V = 2 }
func Alias2()     { h := &holder{}; g := h; h.b = G; g.b.V = 2 }
func Variadic()   { vput(G) }
func vput(bs ...*Box) { bs[0].V = 2 }
func FwdMulti()   { fput(Two()) }
func fput(_ int, b *Box) { b.V = 2 }
func RetClosure() { mk()() }
func mk() func()  { return func() { G.V = 2 } }
func IncCount()   { p := addr(); *p++ }
func LoopAlias()  { var a, b, c *Box; for i := 0; i < 3; i++ { c = b; b = a; a = G }; c.V = 2 }
func ShadowOK() int { G := &Box{}; G.V = 2; Count := 1; Count++; return G.V + Count }
func ReadLocalOK() int { h := &holder{b: G}; n := h.b.V; n++; m := map[string]int{}; m["a"] = n; return m["a"] }
func ErrOK() string { return errX.Error() }
var errX error = &myErr{"x"}
type myErr struct{ s string }
func (e *myErr) Error() string { return e.s }

// The write goes through an embedded pointer, or into a new struct.
type emb struct{ *Box }
type iemb struct{ Setter }

func EmbLit()       { e := &emb{G}; e.V = 2 }
func EmbNew()       { e := new(emb); e.Box = G; e.V = 2 }
func EmbNewM()      { e := new(emb); e.Box = G; e.Set(2) }
func IembNew()      { e := new(iemb); e.Setter = G; e.Set(2) }
func LitHolder()    { h := &holder{b: G}; h.b.V = 2 }
func EmbOK() int    { e := &emb{G}; e.Box = &Box{}; return e.V }
func SwapOK() int   { h := &holder{b: G}; h.b = &Box{}; return 1 }
