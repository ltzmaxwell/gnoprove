package name_env

// The closure env field is lit1_env_s; a local of that spelling must not be it.
// @ ensures result == 2
func F() int {
	s := 1
	lit1_env_s := 2
	f := func() int { return s }
	_ = lit1_env_s
	return f()
}
