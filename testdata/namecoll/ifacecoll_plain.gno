package main

type I interface{ Get() int }

func I_Get(i I) int { panic("boom") }

func Calls(i I) int {
	return i.Get()
}

func main() { println(Calls(nil)) }
