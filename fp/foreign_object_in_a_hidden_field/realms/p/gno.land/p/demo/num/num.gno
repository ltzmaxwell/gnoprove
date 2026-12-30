package num

type Box struct{ N int }

type P struct{ in *Box }

func (p *P) Put(b *Box) { p.in = b }

func Set(p *P) { p.in.N = 5 }
