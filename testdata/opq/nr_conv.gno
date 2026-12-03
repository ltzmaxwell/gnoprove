package nr_conv

var G = [1]int{7}

// @ ensures res0 == 1
func F(cb func(any)) int {
	p := (*[1]int)(make([]int, 1))
	p[0] = 1
	cb(any(p))
	return p[0]
}
