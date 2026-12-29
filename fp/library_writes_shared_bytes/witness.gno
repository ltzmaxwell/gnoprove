package lwsb

import "bytes"

// @ use "std/bytes"

// @ ensures result == 1
func F() byte {
	arr := []byte{0, 0}
	b := bytes.NewBuffer(arr[:0])
	arr[0] = 1
	b.WriteByte(9)
	return arr[0]
}
