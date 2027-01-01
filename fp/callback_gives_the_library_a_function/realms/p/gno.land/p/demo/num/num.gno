package num

func Write(g func() func()) { f := g(); f() }
