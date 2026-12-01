package f3witness

// F3 (calls.go guarded forget, 2026-11-30): the caller holds arr/off/len but
// not cap, boxes the slice into an opaque call, then reads an element. The
// direct unguarded forget must fail on the unheld cap, so `res0 == 7` is not
// verified -- fails closed, not a false proof (VM answer is 5).

// TakeCap keeps the cap cell and gives arr/off/len back.
// @raw requires acc(s.slice_arr, 1/4) && acc(s.slice_off, 1/4) && acc(s.slice_len, 1/4) && acc(s.slice_cap, 1/1)
// @raw ensures acc(s.slice_arr, 1/4) && acc(s.slice_off, 1/4) && acc(s.slice_len, 1/4)
func TakeCap(s []int) { println(cap(s)) }

// @ ensures res0 == 7
func F(cb func(any)) int {
	t := []int{7, 2}
	TakeCap(t)
	cb(t)
	return t[0]
}

func main() {
	println(F(func(x any) { x.([]int)[0] = 5 }))
}
