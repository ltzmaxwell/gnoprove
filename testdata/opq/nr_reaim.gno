package nr_reaim

var G = []int{7}

type Box struct{ M map[string]*[]int }

// @ ensures res0 == 1
func F(cb func(*Box)) int {
	s := []int{1}
	b := Box{M: map[string]*[]int{"k": &s}}
	cb(&b)
	return s[0]
}
