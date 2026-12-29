package esv159

type P struct{ N uint8 }

/*@
pure func Fits(p P) bool { p.N <= 255 }
@*/

// @ requires forall p P :: {Fits(p)} Fits(p)
// @ ensures result < 255
func F(u uint8) uint8 {
	// @ assert Fits(P{u + 1})
	return u
}
