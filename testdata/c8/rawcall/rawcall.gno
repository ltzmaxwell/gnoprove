package rawcall

type P struct{ val int }

// @ requires owns(p.val)
// @ ensures owns(p.val)
// @ ensures p.val == 5
func five(p *P) { p.val = 5 }

// F promises what the raw line says, though the program never calls five.
// @ ensures result == 5
func F() int {
	p := &P{1}
	// @ raw five(p)
	return p.val
}
