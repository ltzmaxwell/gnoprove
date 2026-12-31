package fallthroughafteraredeclaredname

// @ ensures result == 51
func F() int {
	r := 0
	switch a := 1; a {
	case 1:
		a := 5
		r = a
		fallthrough
	case 2:
		r = r*10 + a
	}
	return r
}
