package a

// @ ensures result == 1
func Clo() (result int) {
	s := []int{1, 2, 3}
	f := func() { s = s[:1] }
	for range s {
		f()
		result++
	}
	return
}
