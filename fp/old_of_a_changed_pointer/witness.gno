package oldofachangedpointer

type Box struct{ n int }

// @ pure
func id(p *Box) *Box { return p }

// Swap says whether p is still the box it was given.
//
// @ requires p != nil && q != nil && owns(*p) && owns(*q)
// @ ensures  owns(*q)
func Swap(p, q *Box) bool {
	was := id(p)
	p = q
	// @ assert id(p) == old(id(p))
	return id(p) == was
}
