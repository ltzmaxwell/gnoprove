package nr_okrole

type U struct{ Y int }

// @ ensures res0 == 2
func F(cb func(ps []*[]int)) int {
	u := U{Y: 2}
	s := []int{1}
	ps := []*[]int{&s}
	cb(ps)
	return u.Y
}
