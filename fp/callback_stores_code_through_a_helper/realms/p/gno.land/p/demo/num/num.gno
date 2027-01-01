package num

type K struct{ F func() }

func RunK(g func() *K) { k := g(); k.F() }
