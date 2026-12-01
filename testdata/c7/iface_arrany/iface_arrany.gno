package iface_arrany

// @ ensures res == true
func Eq(x int) (res bool) {
	var i any = [1]any{x}
	return i == i
}
