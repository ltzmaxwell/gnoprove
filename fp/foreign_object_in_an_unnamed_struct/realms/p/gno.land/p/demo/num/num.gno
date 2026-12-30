package num

type Box struct{ N int }

type P struct{ in *Box }

func (p *P) Put(b *Box) {
	x := struct{ in *Box }{b}
	*p = x
}

func Set(s []*P) { s[0].in.N = 5 }
