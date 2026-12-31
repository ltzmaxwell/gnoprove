package predbox


type Box struct{ N int }

func (b *Box) Set(n int) { b.N = n }
