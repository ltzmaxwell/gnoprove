package oldofavariablesetbeforeabreak

type Box struct{ n int }

// @ pure
func pick(p *Box, k int) int { return k }

// @ requires ownsAll(xs) && ownsAll(ys)
func Broken(xs, ys []int, c bool) bool {
	was := len(xs)
	for {
		xs = ys
		if c {
			break
		}
		return true
	}
	// @ assert len(xs) == old(len(xs))
	return len(xs) == was
}

func Go(p *Box, k int, c bool) bool {
	was := pick(p, k)
	for i := 0; i < 2; i++ {
		if c {
			k = 7
			continue
		}
		return true
	}
	// @ assert pick(p, k) == old(pick(p, k))
	return pick(p, k) == was
}
