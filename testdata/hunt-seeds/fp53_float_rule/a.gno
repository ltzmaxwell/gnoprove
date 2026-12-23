package a

// Each rule compares a float that may be a NaN, so every claim is false.

func Hidden(x int, y float64) {
	if x > 0 {
		x := y
		// @ assert x == x
		_ = x
	}
}

// @ ensures any(x) == any(x)
func Boxed(x float64) {}

// @ requires b == any(x)
// @ ensures any(x) == b
func Mixed(x float64, b any) float64 { return x + 1 }
