// Gno lets a parameter or named result take a built-in's name: every claim
// below is false on the VM.
package a

// @ ensures result == 42
func param(panic func(string)) int {
	panic("x")
	return 1
}

// @ ensures n == 42
func named() (panic func(string), n int) {
	panic = func(string) {}
	panic("x")
	return panic, 1
}

// @ requires acc(*p)
// @ ensures result == 1
func writes(p *int, print func(*int)) int {
	*p = 1
	print(p)
	return *p
}

// @ requires acc(*p)
// @ ensures result == 1
func writesln(p *int, println func(*int)) int {
	*p = 1
	println(p)
	return *p
}
