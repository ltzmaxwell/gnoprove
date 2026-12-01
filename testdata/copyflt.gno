package copyflt

// copy on a []float64: the model's postconditions read viewFlt, which the
// prelude does not declare, so the helper declares it.
func clone(xs []float64) []float64 {
	out := make([]float64, len(xs))
	copy(out, xs)
	return out
}
