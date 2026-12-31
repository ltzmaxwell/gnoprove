package num

type Box struct{ N int }

func Set(b *Box) { b.N = 5 }

type K struct{ b *Box }

func NewK(b *Box) *K { return &K{b} }

func (k *K) Put(b *Box) { k.b = b }

func (k *K) Get() *Box { return k.b }

type W struct{ K *K }

func (k *K) Wrap() W { return W{k} }
