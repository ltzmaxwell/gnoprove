package p

// Every claim here is false: a var in one block is not the var in another,
// whether their types differ or not.

// @ ensures res0 == 3
func TwoTypes(c bool) int {
	if c {
		var x int = 4
		return x
	}
	var x string = "abc"
	return len(x)
}

// @ ensures res0 == 2
func Outer(c bool) int {
	var n int = 1
	if c {
		var n int = 2
		_ = n
	}
	return n
}

// @ ensures res0 == 1
func Inner(c bool) int {
	var n int = 1
	if c {
		var n int = 2
		return n
	}
	return n
}

// @ ensures res0 == 7
func AfterLoop() int {
	var s int = 1
	for i := 0; i < 1; i++ {
		var s string = "seven"
		_ = s
	}
	return s
}

// @ ensures res0 == 1
func Captured() int {
	var n int = 1
	f := func() {
		var n int = 5
		_ = n
	}
	f()
	n = 2
	return n
}
