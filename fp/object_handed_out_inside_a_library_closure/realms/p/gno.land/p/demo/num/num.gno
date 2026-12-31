package num

type Box struct{ N int }

func (b *Box) Setter() func() { return func() { b.N = 5 } }
