package main

// v holds []int{2}: comparing it with a slice inside an interface panics.
// @ nopanic
func F(v any) bool {
	nil := any([]int{1})
	return v != nil
}

func main() { println(F([]int{2})) }
