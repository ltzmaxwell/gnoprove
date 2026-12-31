package num

type Box struct{ N int }

type Hold struct{ B *Box }

func (h *Hold) Put(b *Box) { h.B = b }

func X(g func(*Hold)) {
	h := &Hold{}
	g(h)
	h.B.N = 5
}
