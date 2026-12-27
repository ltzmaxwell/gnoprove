// PKGPATH: gno.land/p/demo/thru
package thru

type Box struct{ V int }

func (b *Box) Inc() { b.V++ }

type Hold struct{ B *Box }

func (h *Hold) Run() { h.B.V = 9 }

type Ref struct{ B *Box }

func (r Ref) Do()      { r.B.V = 9 }
func (r Ref) Get() int { return r.B.V }

type Deep struct{ H *Hold }

func (d *Deep) Run() { d.H.B.V = 9 }

func Set(b *Box)             { b.V = 9 }
func Id(b *Box) *Box         { return b }
func Loop(b *Box)            { for i := 0; i < 2; i++ { b = Id(b); b.V = 9 } }
func Two(b *Box) (int, *Box) { return 1, b }
func ViaTwo(b *Box)          { _, c := Two(b); c.V = 9 }
func ViaPtr(b *Box)          { p := &b; (*p).V = 9 }
func ViaRef(b *Box)          { Ref{b}.Do() }
func Rec(b *Box, n int)      { if n == 0 { b.V = 9; return }; Rec(b, n-1) }
func Late(b *Box)            { defer Ref{b}.Do() }
func Named(b *Box) (f func()) { f = func() { b.V = 9 }; return }
func ByExpr(b *Box)          { (*Box).Inc(b) }
func Put(h *Hold, b *Box)    { h.B = b }
func PutDeep(d *Deep, b *Box) { d.H = &Hold{B: b} }

func Inc(b *Box)           { b.Inc() }
func IncLater(b *Box) func() { return func() { b.Inc() } }
func Shadow(b *Box)        { { b := &Box{}; b.V = 9 } }
func Copy(b *Box) int      { c := *b; c.V = 9; return c.V }
func Read(b *Box) func() int { return func() int { return b.V } }

type Twin struct{ V int }
type List []int

var fixed = &Box{}

func ToTwin(b *Box) *Twin  { return (*Twin)(b) }
func ToAny(b *Box) bool    { _, ok := any(b).(*Box); return ok }
func ToList(s []int) List  { return List(s) }
func FixedTwin() int       { return (*Twin)(fixed).V }
func (b *Box) Self() *Twin { return (*Twin)(b) }
func Same(b *Box) *Box     { return (*Box)(b) }
func Value(b *Box) Twin    { return Twin(*b) }
func Text(s []byte) string { return string(s) }

type Row [1]*Box

func (r Row) Set() { r[0].V = 9 }

type Emb struct{ Ref }

func MkRef(b *Box) Ref    { return Ref{b} }
func (r Ref) Give(b *Box) { b.V = 9 }
func (r Ref) Inc()        { r.B.Inc() }

type EmbP struct{ *Ref }

type Pair struct {
	Other *Box
	Ref
}
