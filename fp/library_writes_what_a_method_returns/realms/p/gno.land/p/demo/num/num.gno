package num

type Box struct{ N int }

type G interface{ Get() *Box }

func Set(g G) { g.Get().N = 5 }
