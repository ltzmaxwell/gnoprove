package num

type Box struct{ N int }

func (b *Box) Set() { b.N = 5 }

func Set(b *Box) { b.N = 5 }

type Getter interface{ Get() *Box }

type Visitor interface{ Visit(b *Box) }

type K struct{ b *Box }

func NewK(b *Box) *K { return &K{b} }

func (k *K) Set() { k.b.N = 5 }

func (k *K) Put(b *Box) { k.b = b }

func (k *K) Get() *Box { return k.b }

type Hold struct {
	B *Box
	V any
}
type Bm struct{ m map[string]*Box }

func NewBm() *Bm { return &Bm{map[string]*Box{}} }

func (b *Bm) Put(x *Box) { b.m["k"] = x }

func (b *Bm) Get() *Box { return b.m["k"] }

type Bs struct{ l []*Box }

func NewBs() *Bs { return &Bs{make([]*Box, 1)} }

func (b *Bs) Put(x *Box) { b.l[0] = x }

func (b *Bs) Get() *Box { return b.l[0] }

func SetAll(bs []*Box) { bs[0].N = 5 }

type T struct{ f func() *Box }

func NewT(b *Box) *T { return &T{func() *Box { return b }} }

func (t *T) SetF() { t.f().N = 5 }

type VI struct{ I Getter }

func (v VI) SetAll() { v.I.Get().N = 5 }
