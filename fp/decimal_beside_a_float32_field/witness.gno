package decimalbesideafloat32field

type T struct{ x float32 }

// @ requires t.x == 0.1
// @ ensures result == 0.1
func F(t T) float64 { return float64(t.x) }
