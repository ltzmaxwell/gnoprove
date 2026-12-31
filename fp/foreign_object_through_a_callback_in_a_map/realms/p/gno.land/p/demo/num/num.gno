package num

type Box struct{ N int }

type K struct{ b *Box }

func NewK(b *Box) *K                 { return &K{b} }
func (k *K) Put(b *Box)              { k.b = b }
func (k *K) Get() *Box               { return k.b }
func Set(b *Box)                     { b.N = 5 }
type H struct{ m map[int]func(map[int]*K) }

func (h *H) On(f func(map[int]*K)) {
	h.m = map[int]func(map[int]*K){}
	h.m[0] = f
}
func (h *H) Fire(k *K) { h.m[0](map[int]*K{0: k}) }
