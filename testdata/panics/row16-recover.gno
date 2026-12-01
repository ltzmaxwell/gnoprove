package main

func F() (r any) {
	defer func() { r = recover() }()
	panic("caught by recover")
}

func main() { println(F()) }
