package num

type Box struct{ N int }

type K struct{ b *Box }

func NewK(b *Box) *K                 { return &K{b} }
func (k *K) Put(b *Box)              { k.b = b }
func (k *K) Get() *Box               { return k.b }
func Set(b *Box)                     { b.N = 5 }
type Eacher interface{ Each(func(map[int]*K)) }

type E struct{ K *K }

func (e E) Each(f func(map[int]*K)) { f(map[int]*K{0: e.K}) }
