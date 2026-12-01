package p

// The || is inside a string literal, so it binds nothing: this is a plain
// conjunction and the full grants still earn the separation premise.
// @ requires tag == "a || b" && ownsAll(xs) && ownsAll(zs)
// @ ensures true
func ParamOtherStr(xs, zs []int, tag string) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}
