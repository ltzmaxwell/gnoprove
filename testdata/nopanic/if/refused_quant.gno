package main

// @ nopanic if forall i int :: 0 <= i && i < len(s) ==> s[i] != 0
func F(s []int) int { return len(s) }

func main() { println(F(nil)) }
