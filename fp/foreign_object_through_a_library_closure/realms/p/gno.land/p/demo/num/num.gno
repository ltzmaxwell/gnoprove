package num

type Box struct{ N int }

type K struct{ b *Box }

func NewK(b *Box) *K                 { return &K{b} }
func (k *K) Put(b *Box)              { k.b = b }
func (k *K) Get() *Box               { return k.b }
func Set(b *Box)                     { b.N = 5 }
func (k *K) Eacher() func(func(map[int]*K)) {
	return func(f func(map[int]*K)) { f(map[int]*K{0: k}) }
}
