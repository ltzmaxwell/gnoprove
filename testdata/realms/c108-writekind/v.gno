// PKGPATH: gno.land/r/c108/writekind
package writekind

// Box is this realm s own type.
type Box struct {
	N int
}

// Put writes every shape T108 checks: field, element, append, copy, pointee.
// With no contract, each stamp check is what fails first.
func Put(p *Box, xs []int, n *int) {
	p.N = 1
	xs[0] = 2
	xs = append(xs, 3)
	copy(xs, xs)
	*n = 4
}
