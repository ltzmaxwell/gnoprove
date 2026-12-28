package hold

type Box struct{ V int }

type Hold struct{ B *Box }

func Copy(a, b *Hold) { a.B = b.B }

func (h *Hold) Run() { h.B.V = 9 }
