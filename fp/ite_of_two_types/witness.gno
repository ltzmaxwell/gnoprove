package iteoftwotypes

type B bool

// @ ensures result == ite(c, true, f)
func F(c bool, f B) any {
	if c {
		return true
	}
	return bool(f)
}
