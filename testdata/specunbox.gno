package chal3specunbox

// @ ensures result.(int64) == 1
func IntAsInt64() any {
	return 1
}

// @ ensures result.(int) == 0
func StrAsInt() any {
	return int32(0)
}

type T struct{ n int }

// @ ensures result.(int) == result.(int)
func NilBoxAsInt() any {
	var p *T
	return p
}
