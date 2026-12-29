package num

type Box struct{ n int }

func (b *Box) Put(p *int) { *p = 5 }
