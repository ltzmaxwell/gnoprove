package heapmovedreturn

type Pager struct {
	page  int
	count int
}

// @ requires acc(p.page)
// @ ensures  acc(p.page) && p.page == old(p.page) + 1
func (p *Pager) next() {
	p.page = p.page + 1
}

// @ requires acc(p.count)
// @ ensures  acc(p.count) && p.count == n
func setCount(p *Pager, n int) {
	p.count = n
}

// pageOf takes its argument by value: a heap-moved local passed here is copied.
// @ ensures res == p.page
func pageOf(p Pager) (res int) {
	return p.page
}

// moved is returned by value after a pointer-receiver call moved it to the heap.
// @ ensures res.page == 2 && res.count == 0
func moved() (res Pager) {
	p := Pager{page: 1}
	p.next()
	return p
}

// addressed is returned by value after its address was taken.
// @ ensures res0.count == 7 && res1 == nil
func addressed() (Pager, error) {
	p := Pager{}
	setCount(&p, 7)
	return p, nil
}

// stored copies the heap-moved local into a plain value and a value parameter.
// @ ensures res == 4
func stored() (res int) {
	p := Pager{page: 1}
	p.next()
	q := p
	p.next()
	res = q.page + pageOf(p) - 1
	return
}
