package lib

type T struct{ X int }
type H struct{ P *T }
type HH struct{ H H }
type E struct{ T }
type EP struct{ *T }
type PT *T
type AT = T
type L1 struct{ P *L2 }
type L2 struct{ P *L3 }
type L3 struct{ P *L4 }
type L4 struct{ P *L5 }
type L5 struct{ P *T }

func Set(p *T)         { p.X = 7 }
func SetPP(p **T)      { (**p).X = 7 }
func SetH(h H)         { h.P.X = 7 }
func SetHP(h *H)       { h.P.X = 7 }
func SetHH(h HH)       { h.H.P.X = 7 }
func SetE(e *E)        { e.X = 7 }
func SetEP(e EP)       { e.X = 7 }
func SetPT(p PT)       { p.X = 7 }
func SetAT(p *AT)      { p.X = 7 }
func SetL(l *L1)       { l.P.P.P.P.P.X = 7 }
func SetLV(l L1)       { l.P.P.P.P.P.X = 7 }
func SetVar(ps ...*T)  { ps[0].X = 7 }
func SetAny(xs ...any) { xs[0].(*T).X = 7 }
func SetS(s []*T)      { s[0].X = 7 }
func SetSI(s []int)    { s[0] = 7 }
func SetM(m map[string]*T) { m["k"].X = 7 }
func SetMK(m map[*T]int) { for k := range m { k.X = 7 } }
func SetArr(a [1]*T)   { a[0].X = 7 }
func SetPArr(a *[2]int) { a[0] = 7 }
func SetInt(p *int)    { *p = 7 }

func (t *T) Bump()  { t.X = 7 }
func (h H) Bump()   { h.P.X = 7 }

var kept *T
var keptI *int
var keptF func()

func Keep(p *T)      { kept = p }
func KeepI(p *int)   { keptI = p }
func Fire()          { if kept != nil { kept.X = 7 }; if keptI != nil { *keptI = 7 }; if keptF != nil { keptF() } }
func KeepF(f func()) { keptF = f }
func Run(f func())   { f() }
func Id(p *T) *T     { return p }
func Mk(p *T) func() { return func() { p.X = 7 } }
func RunP(f func(*T), p *T) { f(p) }
func Give(f func(*T)) { if kept != nil { f(kept) } }
func Nop()           {}
func Two(p *T) (*T, int) { return p, 1 }
func Ret7(p *T) int  { p.X = 7; return 7 }

type Box struct{ p *T }

func NewBox() *Box     { return &Box{} }
func (b *Box) Put(p *T) { b.p = p }
func (b *Box) Poke()    { b.p.X = 7 }

type I interface{ Set() }

func Call(i I) { i.Set() }

type T2 struct{ X int }

func (t *T2) Set() { t.X = 7 }

func CallP(f func() *T)   { f().X = 7 }
func CallI(f func() *int) { *f() = 7 }

type N struct {
	X int
	G func() *N
}

func PokeN(n *N) { n.G().X = 7 }

type PN *CN
type CN struct {
	Next PN
	V    int
}

func SetCN(n *CN) { n.Next.Next.Next.V = 99 }

type AN = *DN
type DN struct {
	Next AN
	V    int
}

func SetDN(n *DN) { n.Next.Next.Next.V = 99 }

type C1 struct{ P *C2 }
type C2 struct{ P *C3 }
type C3 struct {
	P *C1
	V int
}

func SetC1(c *C1) { c.P.P.P.P.P.V = 99 }

type AA struct {
	K [1][1]*AA
	V int
}

func SetAA(a *AA) { a.K[0][0].K[0][0].K[0][0].V = 99 }

type IN struct {
	Next I
	V    int
}

func (n *IN) Set() {}
func SetIN(n *IN)  { n.Next.(*IN).Next.(*IN).V = 99 }

type EN struct {
	*EN
	V int
}

func SetEN(n *EN) { n.EN.EN.EN.V = 99 }

func SetP3(p ***int) { ***p = 7 }

type SN struct {
	S []SN
	V *int
}

func SetSN(n SN) { *n.S[0].S[0].S[0].V = 7 }

func SetCap(s []int) { s = s[:cap(s)]; s[len(s)-1] = 7 }

func Take2(p *T, n int)       { p.X = 7 }
func SetFV(n int, ps ...*T)   { ps[0].X = 7 }
func SetVar2(ps ...*T)        { ps[1].X = 7 }
func SetAny2(xs ...any)       { xs[1].(*T).X = 7 }
func SetIface(x any)          { x.(*T).X = 7 }
func (e *E) Poke()            { e.X = 7 }

type PBox struct{ P *T }

var keptBox *PBox

func KeepBox(b *PBox) { keptBox = b }
func FireBox()        { if keptBox != nil && keptBox.P != nil { keptBox.P.X = 7 } }

// T223 witnesses: opaque code that writes through a value it is handed.
type Poker interface{ Poke() }

func PokeError(e error) { e.(Poker).Poke() }

type Boxer interface{ Get() I }

func CallBox(b Boxer) { b.Get().Set() }

// chal additions
type Incer interface{ Inc() }

var keptInc Incer

func KeepInc(i Incer) { keptInc = i }
func FireInc()        { if keptInc != nil { keptInc.Inc() } }

func SetAnyS(x any) { x.([]*T)[0].X = 7 }
func SetAnyM(x any) { x.(map[string]*T)["k"].X = 7 }
func SetAnyH(x any) { x.(H).P.X = 7 }
func SetAnyHH(x any) { x.(*HH).H.P.X = 7 }

type wrapErr struct{ p *T }

func (w *wrapErr) Error() string { return "w" }
func Wrap(p *T) error           { return &wrapErr{p} }
func Unwrap7(e error)           { e.(*wrapErr).p.X = 7 }

// T235 witnesses: a sealed, self-referring foreign object: no exported field.
type LN struct {
	next *LN
	t    *T
}

func NewLN() *LN        { return &LN{} }
func (l *LN) Push(p *T) { l.t = p }
func (l *LN) PokeAll() {
	for n := l; n != nil; n = n.next {
		if n.t != nil {
			n.t.X = 7
		}
	}
}


type inner struct{ X int }

type EB struct{ *inner }

func NewEB() *EB   { return &EB{&inner{}} }
func (b *EB) Poke() { b.X = 7 }

type VB struct{ inner }

func NewVB() *VB   { return &VB{} }
func (b *VB) Poke() { b.X = 7 }

type RB struct{ t T }

func NewRB() *RB     { return &RB{} }
func (b *RB) Ptr() *T { return &b.t }
func (b *RB) Poke()   { b.t.X = 7 }

type SB struct{ s []*T }

func (b *SB) Put(s []*T) { b.s = s }
func (b *SB) Poke()      { b.s[0].X = 7 }

func FireB() bool { Fire(); return true }
func FireI() int  { Fire(); return 1 }

type KB struct{ n int }

func (b *KB) Set()   {}
func (b *KB) Set_g() { Fire() }

type KC struct{ n int }

func (b *KC) Set()   { Fire() }
func (b *KC) Set_g() {}

type FB struct{ f func() }

func (b *FB) PutF(f func()) { b.f = f }
func (b *FB) Run()          { b.f() }

type VB2 struct{ inner }

func (b *VB2) Set() { b.X = 7 }

// T245: read back what Keep stored, and opaque calls with pure results.
func Get() *T        { return kept }
func Pair() (int, string) { return 1, "x" }
func RetS() string   { return "x" }

type Setter interface{ Set() }
type AnyBox struct{ v Setter }

func NewAnyBox() *AnyBox       { return &AnyBox{} }
func (b *AnyBox) Put(v Setter) { b.v = v }
func (b *AnyBox) Poke()        { b.v.Set() }
