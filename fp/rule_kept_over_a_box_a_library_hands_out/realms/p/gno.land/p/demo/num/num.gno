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
type T struct{ b *Box }

func NewT(b *Box) *T { return &T{b} }

func (t *T) Out() map[int]*Box { return map[int]*Box{0: t.b} }

func SetX(x map[int]*Box) { x[0].N = 5 }
