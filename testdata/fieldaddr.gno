package x

// &x.f on a scalar field. The field holds a one-cell object rather than the
// value, so the pointer and the field name the same location -- which is
// what makes a write through the pointer visible in the field.

type Counter struct {
	n    int
	tag  string
	next *Counter
}

// @ requires acc(c.n)
// @ requires c.n < 9223372036854775807
// @ ensures  acc(c.n) && c.n == old(c.n) + 1
func bump(c *Counter) {
	p := &c.n
	*p = *p + 1
}

// @ requires acc(p)
// @ ensures  acc(p) && *p == 7
func set7(p *int) {
	*p = 7
}

// Handing a field's address to someone else: what they write is what the
// field holds afterwards.
// @ requires acc(c.n)
// @ ensures  acc(c.n) && c.n == 7
func seven(c *Counter) {
	set7(&c.n)
}

// A pointer field is a location too.
// @ requires acc(c.next)
// @ ensures  acc(c.next) && c.next == nil
func clear(c *Counter) {
	p := &c.next
	*p = nil
}

// @ requires acc(c.tag)
// @ ensures  acc(c.tag) && c.tag == "hi"
func label(c *Counter) {
	p := &c.tag
	*p = "hi"
}

// Two reads of the same field through different names agree.
// @ requires acc(c.n) && c.n == 3
// @ ensures  acc(c.n)
// @ ensures  res0 == 6
func twice(c *Counter) int {
	p := &c.n
	return c.n + *p
}

// Copying the struct copies the field. The cell belongs to the object it
// was allocated in, so a value taken out of one is not a window back into
// it -- which is what keeps &c.n from making every Counter share an int.
// @ requires acc(c.n) && acc(c.tag) && acc(c.next) && c.n == 1
// @ ensures  acc(c.n) && acc(c.tag) && acc(c.next) && c.n == 1
// @ ensures  res0 == 2
func copied(c *Counter) int {
	v := *c
	v.n = 2
	return v.n
}

// A fresh object gets a cell of its own, so two of them are independent.
// @ ensures acc(res.n) && res.n == 5
func fresh() (res *Counter) {
	c := &Counter{n: 5}
	d := &Counter{n: 9}
	_ = d
	return c
}

// *c = v writes into the object the caller can see. The boxed field keeps
// its cell -- the value goes in, the cell is not replaced -- so a pointer
// taken earlier still names it.
// @ requires acc(c.n) && acc(c.tag) && acc(c.next)
// @ ensures  acc(c.n) && acc(c.tag) && acc(c.next) && c.n == 4
// @ ensures  res0 == 4
func overwrite(c *Counter) int {
	p := &c.n
	*c = Counter{n: 4}
	return *p
}

// A struct-typed field is a location too, and nesting composes: reaching
// through it needs permission to the reference as well as to what it leads
// to, which is what the generated `acc` chain says.
type Inner struct{ a int }
type Outer struct{ in Inner }

// @ requires acc(o.in) && acc(o.in.a)
// @ ensures  acc(o.in) && acc(o.in.a) && o.in.a == 3
func setInner(o *Outer) {
	p := &o.in
	p.a = 3
}

// &v.f on a local struct value: the field needs a location, so the struct
// holding it is moved to the heap for its whole life -- the same rule that
// &v already follows, one level down.
// @ ensures res0 == 9
func local() int {
	var c Counter
	p := &c.n
	*p = 9
	return c.n
}
