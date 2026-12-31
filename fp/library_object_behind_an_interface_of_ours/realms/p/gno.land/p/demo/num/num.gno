package num

type Box struct{ N int }

type R struct{ f func() *Box }

func NewR(f func() *Box) *R { return &R{f} }

func (r *R) Run() { r.f().N = 5 }

type L struct{ f func(p **Box) }

func NewL(f func(p **Box)) *L { return &L{f} }

func (l *L) Run() { b := &Box{}; l.f(&b); b.N = 5 }

type W struct{ B *Box }

func NewW(b *Box) *W { return &W{b} }

func (w *W) Run() { w.B.N = 5 }

type I interface{ Get() *Box }

type H struct{ i I }

func NewH(i I) *H { return &H{i} }

func (h *H) Run() { h.i.Get().N = 5 }

type C struct{ c *W }

func NewC(b *Box) *C { return &C{&W{b}} }

func (c *C) Run() { c.c.Run() }

type A struct{ a any }

func NewA(a any) *A { return &A{a} }

func (a *A) Run() { a.a.(*Box).N = 5 }

type M struct{ m map[string]*Box }

func NewM(b *Box) *M { return &M{map[string]*Box{"a": b}} }

func (m *M) Run() { m.m["a"].N = 5 }

type S struct{ n int; next Runner }

func NewS(r Runner) *S { return &S{next: r} }

func (s *S) Run() { s.n++; s.next.Run() }

type Runner interface{ Run() }
