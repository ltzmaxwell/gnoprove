package main

type K struct{ w any }

// @ nopanic
func F(k K) int {
	m := map[K]int{}
	return m[k]
}

func main() { println(F(K{w: []int{1}})) }
