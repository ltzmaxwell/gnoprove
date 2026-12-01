package main

// @ nopanic
func F() {
	x := 0
	_ = x
	// @ raw G()
}

func G() { recover() }

func main() { F() }
