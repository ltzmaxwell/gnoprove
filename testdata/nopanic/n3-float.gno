package main

// @ nopanic
func F(x int) int { return int(float64(x)) }

func main() { println(F(1)) }
