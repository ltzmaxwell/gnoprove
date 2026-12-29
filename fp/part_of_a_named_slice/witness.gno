package ponl191

type Ints []int

// @ ensures result
func F1() bool {
	s := Ints{1, 2}
	_, ok := any([]int(s[1:])).([]int)
	return ok
}
