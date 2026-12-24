// PKGPATH: gno.land/p/demo/hold
package hold

type Box struct{ V int }

func (b *Box) Add() { b.V++ }

type Setter interface{ Add() }

type Pair struct {
	N int
	B *Box
}

func (p *Pair) SetIn()     { p.B.V = 2 }
func (p *Pair) AddIn()     { p.B.Add() }
func (p *Pair) SetOwn()    { p.N = 2 }
func (p *Pair) Peek() int  { return p.B.V }
func (p *Pair) Swap(b *Box) { p.B = b }
func (p *Pair) Both()      { p.N = 1; p.B.V = 2 }
func (p *Pair) Local()     { b := p.B; b.V = 3 }
func (p *Pair) Defer()     { defer func() { p.B.V = 4 }() }
func set(b *Box)           { b.V = 5 }
func (p *Pair) Help()      { set(p.B) }
func SetPair(p *Pair)      { p.B.V = 6 }

type Node struct{ P *Pair }

func (n *Node) Deep()    { n.P.B.V = 2 }
func (n *Node) DeepM()   { n.P.SetIn() }
func (n *Node) DeepOwn() { n.P.N = 2 }

type Sl struct{ Bs []*Box }

func (s *Sl) Set() { s.Bs[0].V = 2 }
func (s *Sl) Put(b *Box) { s.Bs[0] = b }

type SlP struct{ Ps []*Pair }

func (s *SlP) Set() { s.Ps[0].B.V = 2 }

type Mp struct{ M map[string]*Box }

func (m *Mp) Set() { m.M["a"].V = 2 }

type If struct{ S Setter }

func (i *If) Set() { i.S.Add() }

type Ar struct{ A [2]*Box }

func (a *Ar) Set() { a.A[1].V = 2 }

type Emb struct{ *Box }

func (e *Emb) Set() { e.V = 2 }

type In struct{ B *Box }
type St struct{ I In }

func (s *St) Set() { s.I.B.V = 2 }

type SlS struct{ Is []In }

func (s *SlS) Set() { s.Is[0].B.V = 2 }

type List struct {
	Next *List
	B    *Box
}

func (l *List) Last() {
	for l.Next != nil {
		l = l.Next
	}
	l.B.V = 2
}

type Val struct{ B *Box }

func (v Val) Set() { v.B.V = 2 }

type Raw struct{ Bs []int }

func (r *Raw) Set() { r.Bs[0] = 2 }

type Fn struct{ F func() }

func (f *Fn) Run() { f.F() }

func Fill(x []int)              { x[0] = 9 }
func FillB(x []*Box)            { x[0] = nil }
func App(x []int) []int         { return append(x[:1], 7) }
func PutM(m map[string]*Box)    { m["z"] = nil }
func Del(m map[string]*Box)     { delete(m, "a") }
func Cp(x []int)                { copy(x, []int{8}) }
func Any(x any)                 { x.(*Box).V = 2 }
func (b *Box) Take(o *Box)      { o.V = 2 }
func (p *Pair) Later() func()   { return func() { p.B.V = 2 } }
func (p *Pair) Loop()           { for _, b := range []*Box{p.B} { b.V = 2 } }
func (p *Pair) Give() *Box      { return p.B }
func (p *Pair) ViaGive()        { p.Give().V = 2 }
func (p *Pair) Zero()           { *p.B = Box{} }
func (p *Pair) Multi()          { p.N, p.B.V = 1, 2 }
func (p *Pair) Copy()           { q := *p; q.B.V = 2 }
func (p *Pair) Ptr()            { pp := &p.B; (*pp).V = 2 }
func (p *Pair) Addr()           { v := &p.B.V; *v = 2 }

type Grid struct{ G [][]int }

func (g *Grid) Set() { g.G[0][0] = 2 }

type MS struct{ M map[string][]int }

func (m *MS) Set() { m.M["a"][0] = 2 }
