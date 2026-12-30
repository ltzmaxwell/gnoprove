package octalindexinalist

// @ ensures result == 11
func F() int {
	s := []int{010: 1}
	return len(s)
}

// @ ensures result == 1
func G() int {
	a := [12]int{010: 1}
	return a[10]
}
