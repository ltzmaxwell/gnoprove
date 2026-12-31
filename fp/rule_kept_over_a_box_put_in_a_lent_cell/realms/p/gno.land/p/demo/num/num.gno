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
type slot struct{ b *Box }

type Cell struct{ s slot }

func (c *Cell) Put(x *Box) { c.s.b = x }

type T struct{ c []*Cell }

func NewT() *T { return &T{[]*Cell{{}}} }

func (t *T) Cell() *Cell { return t.c[0] }

func (t *T) SetAll() { t.c[0].s.b.N = 5 }
