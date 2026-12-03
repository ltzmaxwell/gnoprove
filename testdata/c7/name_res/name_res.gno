package name_res

/*@
contract Cb(x int) int
  ensures result == 7
@*/

// @ requires cb is Cb
func call(cb func(int) int) int {
	return cb(1)
}

// The literal's named result y becomes res0; the local res0 := 7 overwrites
// it, so the body's true result is 1 and the contract's claim of 7 is false.
func F() (r int) {
	return call(func(x int) (y int) {
		y = 1
		res0 := 7
		_ = res0
		return
	})
}
