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
type H struct{ F func(y func(*Box)) }

func (h *H) Go() {
	var s *Box
	h.F(func(b *Box) { s = b })
	s.N = 5
}
