package num

type Box struct{ N int }

type K struct{ b *Box }

func NewK(b *Box) *K { return &K{b} }

func (k *K) Set() { k.b.N = 5 }
