package address

// bump writes through a pointer to an int: the parameter is a one-cell heap
// object, and the generated contract hands the cell back.
// @ requires acc(*n)
// @ requires *n < 9223372036854775807
// @ ensures  acc(*n) && *n == old(*n) + 1
func bump(n *int) {
	*n = *n + 1
}

// setBoth is the shape the corpus actually uses: two out-parameters.
// @ requires acc(*a) && acc(*b)
// @ ensures  acc(*a) && acc(*b)
// @ ensures  *a == v && *b == v
func setBoth(a *int, b *int, v int) {
	*a = v
	*b = v
}

// useBump takes the address of a local, so that local lives in a cell.
// @ ensures res == 8
func useBump() (res int) {
	x := 7
	bump(&x)
	res = x
	return
}

// twoOut shows the local is still readable as a value after the call.
// @ ensures res == 10
func twoOut() (res int) {
	p := 0
	q := 0
	setBoth(&p, &q, 5)
	res = p + q
	return
}

// aliasing is the point of the encoding: two pointers to the same cell see
// each other's writes.
// @ ensures res == 2
func aliasing() (res int) {
	y := 0
	bump(&y)
	bump(&y)
	res = y
	return
}

type Counter struct {
	n int
}

// inc has a pointer receiver, so calling it on an addressable variable takes
// that variable's address implicitly.
// @ requires acc(c.n)
// @ requires c.n < 9223372036854775807
// @ ensures  acc(c.n) && c.n == old(c.n) + 1
func (c *Counter) inc() {
	c.n = c.n + 1
}

// explicitAddress passes &c to a function expecting a pointer.
// @ requires acc(c.n) && c.n < 9223372036854775807 - 1
// @ ensures  acc(c.n) && c.n == old(c.n) + 2
func twice(c *Counter) {
	c.inc()
	c.inc()
}

// addressedStruct keeps a struct local on the heap because its address is
// taken; the mutation through the pointer is visible afterwards.
// @ ensures res == 2
func addressedStruct() (res int) {
	c := Counter{n: 0}
	twice(&c)
	res = c.n
	return
}

// implicitAddress never writes &c: calling a pointer-receiver method on an
// addressable value takes its address for you.
// @ ensures res == 1
func implicitAddress() (res int) {
	c := Counter{n: 0}
	c.inc()
	res = c.n
	return
}
