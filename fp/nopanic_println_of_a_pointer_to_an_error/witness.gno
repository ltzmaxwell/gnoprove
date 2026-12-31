package nopanicprintlnofapointertoanerror

// @ nopanic
func F() int {
	var e error
	println(&e)
	return 1
}
