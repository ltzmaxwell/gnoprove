package num

type Box struct{ N int }

type K struct{ b *Box }

func NewK(b *Box) *K                 { return &K{b} }
func (k *K) Put(b *Box)              { k.b = b }
func (k *K) Get() *Box               { return k.b }
func Set(b *Box)                     { b.N = 5 }
type Taker interface{ Take(map[int]*K) }
type H struct{ a any }

func (h *H) On(a any)  { h.a = a }
func (h *H) Fire(k *K) { h.a.(Taker).Take(map[int]*K{0: k}) }
