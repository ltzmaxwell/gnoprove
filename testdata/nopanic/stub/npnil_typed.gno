package main

type T struct{ x int }

// A typed nil inside an interface is not the nil interface.
// @ ensures result
// @ nopanic
func Ptr() bool {
	var p *T
	var v any = p
	return v != nil
}

// @ ensures result
// @ nopanic
func Slice() bool {
	var s []int
	var v any = s
	return v != nil
}

// @ ensures result
// @ nopanic
func Map() bool {
	var m map[string]int
	var v any = m
	return v != nil
}

func main() { println(Ptr(), Slice(), Map()) }
