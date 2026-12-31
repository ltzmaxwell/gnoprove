package nopanicanythatpointstoitself

// @ nopanic
func F() bool {
	var x any
	x = &x
	return x != nil
}
