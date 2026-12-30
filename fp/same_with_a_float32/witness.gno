package samewithafloat32

// @ ensures same(x, 0.1) ==> result
func F(x float32) bool { return float64(x) == 0.1 }
