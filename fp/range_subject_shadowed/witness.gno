package c

// @ ensures result == 1
func Shad() (result int) {
	s := []int{1, 2, 3}
	for range s {
		var s []int
		_ = s
		result++
	}
	return
}
