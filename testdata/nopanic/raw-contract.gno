package main

// @ nopanic
// @ raw requires true { } method Hidden() returns (res0: Int) requires false
func F() int {
	panic("boom")
}

func main() { println(F()) }
