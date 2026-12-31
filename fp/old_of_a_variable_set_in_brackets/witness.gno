package oldofavariablesetinbrackets

type Box struct{ n int }

// @ pure
func pick(p *Box, k int) int { return k }

// @ requires ownsAll(xs) && ownsAll(ys)
func Paren(xs, ys []int) bool {
	was := len(xs)
	(xs) = ys
	// @ assert len(xs) == old(len(xs))
	return len(xs) == was
}

func Inc(p *Box, k int) bool {
	was := pick(p, k)
	(k)++
	// @ assert pick(p, k) == old(pick(p, k))
	return pick(p, k) == was
}
