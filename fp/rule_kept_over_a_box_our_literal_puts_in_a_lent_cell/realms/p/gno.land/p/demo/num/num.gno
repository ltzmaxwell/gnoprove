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
type Putter interface{ Put(b *Box) }

type Cell struct{ B *Box }

func (c *Cell) Put(b *Box) { c.B = b }

func PutK(k *K, b *Box) { k.b = b }

func Fill(l []*Box, b *Box) { l[0] = b }

func FillM(m map[int]*Box, b *Box) { m[0] = b }

type H struct{ F func(k *K) }

func (h *H) Go() {
	k := &K{}
	h.F(k)
	k.Set()
}

func NewH(f func(k *K)) *H { return &H{f} }

