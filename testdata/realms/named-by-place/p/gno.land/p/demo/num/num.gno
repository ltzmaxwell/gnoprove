package num

type G interface{ Get() []int }

func Set(g G) { g.Get()[0] = 5 }

func Read(g G) int { return g.Get()[0] }

// SetAny asks for the reference by any route.
func SetAny(a any) {
	if g, ok := a.(G); ok {
		g.Get()[0] = 5
	}
}
