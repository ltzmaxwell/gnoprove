package num

type Box struct{ N int }

func Set(b *Box) { b.N = 5 }

type K struct{ b *Box }

func NewK(b *Box) *K { return &K{b} }

func (k *K) Put(b *Box) { k.b = b }

func (k *K) Get() *Box { return k.b }

type W struct{ K *K }

func (w W) Map() map[int]*K { return map[int]*K{0: w.K} }
