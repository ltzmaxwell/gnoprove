package early

// @ ensures result == 0
func ClosureCap() int {
	x := 0
	inc := func() { x = 1 }
	inc()
	return x
}
