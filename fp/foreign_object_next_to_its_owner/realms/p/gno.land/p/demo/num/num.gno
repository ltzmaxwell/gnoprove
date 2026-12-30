package num

type Box struct{ N int }

type P struct{ in *Box }

func New() *P { return &P{&Box{}} }

func (p *P) Same() *P { return &P{in: p.in} }

func Set(s []*P) { s[0].in.N = 5 }
