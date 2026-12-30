package num

type Box struct{ N int }

type P struct{ A *Box }

func (p *P) Set() { p.A.N = 5 }
