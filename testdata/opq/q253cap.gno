package q253cap

// TakeCap keeps the cap cell and gives arr/off/len back.
// @raw requires acc(s.slice_arr, 1/4) && acc(s.slice_off, 1/4) && acc(s.slice_len, 1/4) && acc(s.slice_cap, 1/1)
// @raw ensures acc(s.slice_arr, 1/4) && acc(s.slice_off, 1/4) && acc(s.slice_len, 1/4)
func TakeCap(s []int) { println(cap(s)) }

// @ ensures res0 == 7
func F(cb func([]int)) int {
	t := []int{7, 2}
	TakeCap(t)
	cb(t)
	return t[0]
}

func main() {
	println(F(func(u []int) { u[0] = 5 }))
}
