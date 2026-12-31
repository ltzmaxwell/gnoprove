package p

// The consequent's grant is conditional: ==> binds looser than &&, so this
// clause must earn no premise that xs != zs.
// @ requires ownsAll(zs)
// @ requires xs != zs ==> len(zs) >= 0 && ownsAll(xs)
// @ ensures zs != xs
func Prec(xs, zs []int) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}

// @ requires ownsAll(s)
// @ ensures false
func PrecFalse(s []int) {
	Prec(s, s)
}
