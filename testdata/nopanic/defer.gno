package main

// @ nopanic
func F() { defer func() {}() }

func main() { F() }
