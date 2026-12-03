package nr_ptrstr

var T = "b"

// @ ensures res0 == 2
func F(cb func(ps []**string)) int {
	s := "aa"
	p := &s
	ps := []**string{&p}
	cb(ps)
	return len(*p)
}
