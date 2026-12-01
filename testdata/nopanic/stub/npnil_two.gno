package main

// @ nopanic
func F(v, w any) bool { return v == w }

func main() { println(F(1, 2)) }
