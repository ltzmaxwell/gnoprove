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
type T struct{ f func(b *Box) *Box }

func NewT() *T {
	var s *Box
	return &T{func(b *Box) *Box {
		if b != nil {
			s = b
		}
		return s
	}}
}

func (t *T) Put(x *Box) { t.f(x) }

func (t *T) SetAll() { t.f(nil).N = 5 }
