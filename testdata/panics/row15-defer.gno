package main

func F() {
	defer func() { panic("panic in deferred literal") }()
}

func main() { F() }
