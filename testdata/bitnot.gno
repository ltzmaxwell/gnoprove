package demo

// Unary ^ is exact on a sized integer: 2^n - 1 - x unsigned, -x - 1 signed.

// @ ensures res0 == 250
func notU8() uint8 {
	x := uint8(5)
	return ^x
}

// @ ensures res0 == -6
func notI8() int8 {
	x := int8(5)
	return ^x
}

// @ ensures res0 == 65535 - a
func notU16(a uint16) uint16 { return ^a }
