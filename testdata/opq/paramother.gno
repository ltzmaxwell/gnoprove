package p

// @ requires ownsAll(xs) && ownsAll(zs)
// @ ensures true
func ParamOther(xs, zs []int) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}
