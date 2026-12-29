package pons191

type Name string

// @ ensures result == 1
func F1() int {
	s := Name("abc")
	if s[1:] == "bc" {
		return 1
	}
	return 2
}
