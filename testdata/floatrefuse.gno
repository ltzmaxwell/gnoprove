package floatrefuse

// min and max of floats are refused: on a NaN or a signed zero the result
// is no comparison's pick, and the model says nothing about floats.
func bigger(a float64, b float64) float64 { return max(a, b) }

func smaller(a float64, b float64) float64 { return min(a, b) }

const half = 1 << 1

// A float constant, named or folded, is a named literal; y++ is fAdd.
// @ ensures true
func scaled(x float64) float64 {
	const big = 1.0 / (1 << 70)
	y := x * half
	y++
	return y + big + Pi
}

const Pi = 3.14159265358979323846264338327950288419716939937510582097494459

// A float slice element lives in its own field.
// @ requires acc(s) && len(s) > 1 && acc(s[0]) && acc(s[1])
// @ ensures  acc(s) && acc(s[0]) && acc(s[1])
func less(s []float64) bool { return s[0] < s[1] }
