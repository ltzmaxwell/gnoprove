package main

// @ nopanic
func F(a any) string { return a.(string) }

func main() { println(F("x")) }
