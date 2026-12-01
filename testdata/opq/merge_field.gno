package demo

type O struct{ s []int }

// @ requires accAll(o.s)
// @ ensures accAll(o.s)
// @ ensures len(o.s) == 1 && cap(o.s) >= 1 && o.s[0] == 1
func (o *O) Reset() int {
	o.s = []int{1}
	return 0
}

// @ requires accAll(o.s)
// @ ensures result == 1
func W2(o *O, cb func(a []int, z int)) int {
	cb(o.s, o.Reset())
	return o.s[0]
}

type K struct{ X int }

// @ ensures result == 0
func bump(i *int) int {
	*i = *i + 1
	return 0
}

// @ ensures result == 1
func E(cb func(a *K, z int)) int {
	es := []*K{{X: 5}, {X: 1}}
	i := 0
	cb(es[i], bump(&i))
	return es[i].X
}

// @ ensures result == 0
func repoint(p **K) int {
	*p = &K{X: 1}
	return 0
}

// @ requires acc(o.X)
// @ ensures result == 1
func D(o *K, cb func(a *K, z int)) int {
	p := o
	cb(p, repoint(&p))
	return p.X
}

// @ ensures result == 0
func grow(s *[]int) int {
	*s = append(*s, 0)
	return 0
}

// @ ensures result == 1
func R(cb func(a []int, z int)) int {
	s := []int{1}
	n := 0
	cb(s[:n], grow(&s))
	return s[0]
}
