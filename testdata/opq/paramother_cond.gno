package p

// @ requires ownsAll(zs) && (xs != zs ==> ownsAll(xs))
// @ ensures xs != zs
func ParamOtherCond(xs, zs []int) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}

// @ requires ownsAll(s)
// @ ensures true
func ParamOtherCondAlias(s []int) {
	ParamOtherCond(s, s)
}
