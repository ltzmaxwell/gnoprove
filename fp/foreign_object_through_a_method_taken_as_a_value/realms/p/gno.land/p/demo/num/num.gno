package num

type Box struct{ N int }

type K struct{ b *Box }

func NewK(b *Box) *K    { return &K{b} }
func (k *K) Put(b *Box) { k.b = b }
func (k *K) Get() *Box  { return k.b }
func Set(b *Box)        { b.N = 5 }

type Taker interface{ Take(map[int]*K) }

func Fire(a Taker, k *K) {
	f := a.Take
	f(map[int]*K{0: k})
}

func PutIn(m map[int]*K, b *Box) { m[0].Put(b) }
