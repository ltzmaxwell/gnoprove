package main

// @ nopanic
func F(m map[any]int, k any) int { return m[k] }

func main() { println(F(map[any]int{}, 1)) }
