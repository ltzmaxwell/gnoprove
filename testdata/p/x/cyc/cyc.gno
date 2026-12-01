package cyc

// Contract-less foreign functions over self-referring types (T220). Each
// writes deeper than any fixed walk.

type K struct {
	Kids []*K
	V    int
}

type M struct {
	Next map[string]*M
	V    int
}

type A struct{ B *B }

type B struct {
	A *A
	V int
}

type L struct {
	L *L
	V int
}

type H struct{ P *L }

func SetKids(k *K) { k.Kids[0].Kids[0].Kids[0].V = 99 }

func SetNext(m *M) { m.Next["a"].Next["a"].Next["a"].V = 99 }

func SetAB(a *A) { a.B.A.B.A.B.V = 99 }

// Set writes through a value receiver holding the cyclic pointer.
func (h H) Set() { h.P.L.L.L.L.V = 99 }
