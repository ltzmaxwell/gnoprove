package demo

// @ ensures result == 1
func A1() int {
	hq0 := 1
	hq0_g := 2
	_ = hq0_g
	return hq0
}

// @ ensures result == 1
func A3() int {
	hk1 := 1
	if true {
		hk1_g := 2
		_ = hk1_g
	}
	return hk1
}

// @ ensures result == 1
func A4() (hr3 int) {
	hr3 = 1
	hr3_g := 2
	_ = hr3_g
	return
}

// @ ensures result == 1
func B1() int {
	domain := 1
	domain_g := 2
	_ = domain_g
	return domain
}

// @ ensures result == 1
func B2() int {
	appendInt := 1
	appendInt_g := 2
	_ = appendInt_g
	return appendInt
}

// @ ensures result == 1
func B3() int {
	x_g := 1
	x_g_g := 2
	_ = x_g_g
	return x_g
}
