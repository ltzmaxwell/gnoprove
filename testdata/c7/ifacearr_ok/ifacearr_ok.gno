package ifacearr_ok

// Q and g name float shapes that never reach an interface here, so an
// interface == must still translate and verify.
type Q struct{ w [2]Item }

type Item struct{ f float64 }

var g [2]float64

var q Q

// @ ensures res == 1
func G(a, b any) (res int) {
	if a == b {
		return 1
	}
	return 1
}

func main() {
	println(G(1, 1), g[0], q.w[0].f)
}
