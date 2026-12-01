package main

// @ nopanic
func F(a, b [1]any) bool { return a == b }

func main() { println(F([1]any{[]int{1}}, [1]any{[]int{1}})) }
