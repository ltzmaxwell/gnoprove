package w

// @ requires ownsAll(xs)
// @ ensures accAll(res)
func Copy(xs []int) (res []int) {
	res = make([]int, 0, len(xs))
	for _, x := range xs {
		res = append(res, x)
	}
	return
}
