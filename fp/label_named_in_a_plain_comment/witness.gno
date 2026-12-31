package labelnamedinaplaincomment

type Box struct{ n int }

// @ pure
func pick(p *Box, k int) int { return k }

func F1(p *Box, k int) bool {
	was := pick(p, k)
	// @ label L
	k = 7
	/*
	label L
	*/
	// @ assert pick(p, k) == old[L](pick(p, k))
	return pick(p, k) == was
}

func F2(p *Box, k int) bool {
	was := pick(p, k)
	// @ label L
	k = 7
	/* @ label L */
	// @ assert pick(p, k) == old[L](pick(p, k))
	return pick(p, k) == was
}

func F3(p *Box, k int) bool {
	was := pick(p, k)
	// @ label L
	k = 7
	s := `
label L
`
	_ = s
	// @ assert pick(p, k) == old[L](pick(p, k))
	return pick(p, k) == was
}

func F4(p *Box, k int) bool {
	was := pick(p, k)
	// @ label L
	k = 7
	/*
	//@ label L
	*/
	// @ assert pick(p, k) == old[L](pick(p, k))
	return pick(p, k) == was
}
