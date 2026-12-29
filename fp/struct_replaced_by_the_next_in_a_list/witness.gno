package structreplacedbythenextinalist

type N struct {
	next *N
	w    int
}

// @ ensures result == 3
func F() int {
	c := &N{nil, 3}
	b := &N{c, 2}
	n := N{b, 1}
	p := &n
	n = *n.next
	return p.w
}
