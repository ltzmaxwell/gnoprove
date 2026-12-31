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
type cell struct{ b *Box }

type Bag struct{ c *cell }

func NewBag() *Bag { return &Bag{&cell{}} }

func (b *Bag) Put(x *Box) { b.c.b = x }

func (b *Bag) Get() *Box { return b.c.b }

func (b *Bag) SetAll() { b.c.b.N = 5 }

type U struct{ f func() *Box }

func NewU(f func() *Box) *U { return &U{f} }

func (u *U) SetAll() { u.f().N = 5 }

func SetAll(bs []*Box) {
	for _, b := range bs {
		b.N = 5
	}
}

func SetKs(m map[*Box]int) {
	for k := range m {
		k.N = 5
	}
}

func Ren(b *Box) *Box {
	m := map[*Box]bool{}
	m[b] = true
	for k := range m {
		return k
	}
	return nil
}

func Via(b *Box) {
	m := map[*Box]bool{}
	m[b] = true
	for k := range m {
		k.N = 5
	}
}
