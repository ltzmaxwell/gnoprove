package p

// @ requires accAll(xs, 1/4) && accAll(zs, 1/4)
// @ ensures true
func ParamOtherFrac(xs, zs []int) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}
