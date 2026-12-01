package chal

import "time"

// @ ensures result
func Eq() bool {
	var x any = int64(1)
	var y any = 1
	return x == y
}

// @ ensures result == 1
func Assert() int {
	var x any = int64(1)
	return x.(int)
}

type Addr string

// @ ensures !result
func AddrStr() bool {
	var x any = Addr("g1")
	_, ok := x.(string)
	return ok
}

// @ ensures result
func AddrEq() bool {
	var x any = address("g1")
	var y any = "g1"
	return x != y
}

// @ ensures result == 5
func Dur() int64 {
	var x any = time.Duration(5)
	return x.(int64)
}
