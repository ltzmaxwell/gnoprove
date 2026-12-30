package num

type Box struct{ N int }

type H struct{ B *Box }

func (b *Box) Put(x *Box) { x.N = 5 }

func Set(b *Box) { b.N = 5 }
