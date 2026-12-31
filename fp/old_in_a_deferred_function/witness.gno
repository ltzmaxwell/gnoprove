package oldinadeferredfunction

type Box struct{ n int }

// @ pure
func pick(p *Box, k int) int { return k }

func F(p *Box, k int) (same bool) {
	was := pick(p, k)
	defer func() {
		// @ assert pick(p, k) == old(pick(p, k))
		same = pick(p, k) == was
	}()
	k = 7
	return true
}
