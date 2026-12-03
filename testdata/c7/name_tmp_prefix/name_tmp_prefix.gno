package name_tmp_prefix

// tmp9x is a program local, not the temporary tmp9.
// @ ensures result == 5
func F() int {
	tmp9x := 5
	return tmp9x
}
