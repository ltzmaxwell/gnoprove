package oldofachangedargumentbesideaplace

type Box struct{ n int }

// @ pure
func pick(p *Box, k int) int { return k }

// Seven says whether k is what it was at the start.
func Seven(p *Box, k int) bool {
	was := pick(p, k)
	k = 7
	// @ assert pick(p, k) == old(pick(p, k))
	return pick(p, k) == was
}

// Five leaves r at what it was at the start, which is 0.
//
// @ ensures r == old(pick(p, r))
func Five(p *Box) (r int) {
	r = 5
	return
}
