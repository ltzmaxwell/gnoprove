package main

// A func value inside an interface stays refused (the conversion is).
// @ nopanic
func Func() bool {
	var f func()
	var v any = f
	return v != nil
}

func main() { println(Func()) }
