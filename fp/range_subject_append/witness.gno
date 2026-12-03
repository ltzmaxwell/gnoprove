package b

// @ ensures result == 6
func App() (result int) {
	s := make([]int, 3, 10)
	for range s {
		s = append(s, 1)
		result++
	}
	return
}
