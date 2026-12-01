package main

func F(a any) string { return a.(string) }

func main() { F(1) }
