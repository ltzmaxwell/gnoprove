package num

type C struct{ N int }

type H struct{ P *C }

func (h H) SetV() { h.P.N = 5 }
