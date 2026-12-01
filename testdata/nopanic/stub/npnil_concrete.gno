package main

// @ nopanic
func F(v any) bool { return v == any(1) }

func main() { println(F(1)) }
