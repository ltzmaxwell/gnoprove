package demo

// &T{...} allocates: the result is a pointer to a fresh object on the heap,
// distinct from any other.

type Counter struct {
	label string
	count int
}

// @ ensures acc(res.label) && acc(res.count)
// @ ensures res.label == name && res.count == 0
func newCounter(name string) (res *Counter) {
	return &Counter{label: name}
}

// @ ensures acc(a.count) && acc(b.count)
// @ ensures a != b
// @ ensures a.count == 1 && b.count == 2
func twoAreDistinct() (a *Counter, b *Counter) {
	a = &Counter{count: 1}
	b = &Counter{count: 2}
	return a, b
}
