package fnamed

// A package function named f: the generated function-value parameter of
// ClosureEnv, C_call and the lifted literals must not take its name.

/*@
contract C(a int) int
  requires a >= 0 && a < 1000
  ensures  result > a
@*/

// @ ensures res0 == 1
func f() (res0 int) { return 1 }

// @ requires cb is C
// @ ensures  res0 > 2
func run(cb func(int) int) (res0 int) {
	return cb(2)
}

// @ requires a >= 0 && a < 1000
// @ ensures  res0 > a
func inc(a int) (res0 int) { return a + 1 }

// @ ensures res0 > 2
func useNamed() (res0 int) { return run(inc) }

// @ ensures res0 > 2
func useLit() (res0 int) {
	n := f()
	r := run(func(a int) int {
		if n == 1 {
			return a + n
		}
		return a + 1
	})
	if n == 1 {
		return r
	}
	return 3
}
