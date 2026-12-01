package p

// The raw string ends in a backslash, which does not escape the closing
// backtick: this is a plain && conjunction and earns the premise.
// @ requires tag == `a\` && ownsAll(xs) && ownsAll(zs)
// @ ensures true
func ParamOtherRaw(xs, zs []int, tag string) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}
