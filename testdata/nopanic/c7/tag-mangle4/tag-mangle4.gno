package main

type map_string_int struct{ n int }

// @ nopanic
func Make() any { return map_string_int{n: 1} }

// @ nopanic
func Use() int {
	x := Make()
	_ = x.(map[string]int)
	return 1
}

func main() { println(Use()) }
