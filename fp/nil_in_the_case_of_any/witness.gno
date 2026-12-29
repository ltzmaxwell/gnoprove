package nilcase

// @ ensures result == 0
func Kind() int {
	var x any
	switch x.(type) {
	case any:
		return 1
	}
	return 0
}
