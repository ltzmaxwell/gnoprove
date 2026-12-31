package num

type Box struct{ N int }

func Set(b *Box) { b.N = 5 }

type K struct{ b *Box }

func NewK(b *Box) *K    { return &K{b} }
func (k *K) Put(b *Box) { k.b = b }
func (k *K) Get() *Box  { return k.b }

func PutIn(m map[int]*K, b *Box) { m[0].Put(b) }

type Taker interface{ Take(map[int]*K) }
type H struct{ Taker }
type T2 interface{ Take(map[int]*K); Extra() }
func (h *H) Extra() {}
func run(t T2, k *K) { t.Take(map[int]*K{0: k}) }
func Fire(a Taker, k *K) { run(&H{a}, k) }
