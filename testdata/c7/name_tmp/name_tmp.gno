package name_tmp

// @ ensures result == 1
func one() int { return 1 }

// The call's temporary is tmp0, the same Viper name as the local tmp0; the
// true result is 7, so the claim of 1 must not verify.
// @ ensures result == 1
func F() int {
	tmp0 := 7
	x := one()
	_ = x
	return tmp0
}
