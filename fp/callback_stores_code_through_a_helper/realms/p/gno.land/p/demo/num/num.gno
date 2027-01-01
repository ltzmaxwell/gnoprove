package num

type K struct{ F func() }

func Fill(g func(*K)) { k := &K{}; g(k); k.F() }
