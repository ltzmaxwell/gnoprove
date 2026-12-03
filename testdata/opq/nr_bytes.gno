package nr_bytes

// @ ensures res0 == 1
func F(cb func(ps []*[][]byte)) int {
	bs := [][]byte{{1}}
	ps := []*[][]byte{&bs}
	cb(ps)
	return int(bs[0][0])
}
