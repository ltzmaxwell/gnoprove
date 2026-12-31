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
type Doer interface{ Do(y func(*Box)) }

func Go(f Doer) {
	var s *Box
	f.Do(func(b *Box) { s = b })
	s.N = 5
}

type H struct{ f Doer }

func NewH(f Doer) *H { return &H{f} }

func (h *H) Go() {
	k := &K{}
	h.f.Do(k.Put)
	k.Set()
}

type Filler interface{ Fill(k *K) }

type H2 struct{ F Filler }

func (h *H2) Go() {
	k := &K{}
	h.F.Fill(k)
	k.Set()
}
