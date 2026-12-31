package nopanicblanksinastring

// @ nopanic if s != "a  b"
func F(s string) {
	if s == "a b" {
		panic("x")
	}
}
