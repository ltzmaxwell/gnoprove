package main

// @ nopanic
func R6BodyRaw() int {
	/*@raw assert true @*/
	panic("boom")
}

func main() { println(R6BodyRaw()) }
