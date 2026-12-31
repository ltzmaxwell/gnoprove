package bytewrap

// @ nopanic if len(s) == 1 && s[0]+1 < 5
func F(s string) int {
	if s == "\xff" {
		panic("x")
	}
	return 1
}
