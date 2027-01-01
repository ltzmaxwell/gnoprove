package num

func RunL(g func() []func()) { l := g(); l[0]() }
