// One Gno type, two spellings: every claim below is false on the VM.
package a

// @ ensures result
func ptr() bool { var x *rune; var y *int32; return any(x) != any(y) }

// @ ensures result
func pp() bool { var x **byte; var y **uint8; return any(x) != any(y) }

// @ ensures result
func arr() bool { var x *[2]byte; var y *[2]uint8; return any(x) != any(y) }

// @ ensures result
func mp() bool { var x *map[string]rune; var y *map[string]int32; return any(x) != any(y) }

// @ ensures result
func fn() bool { var x *func(a byte) rune; var y *func(b uint8) int32; return any(x) != any(y) }

// @ ensures result
func st() bool { var x *struct{ B byte }; var y *struct{ B uint8 }; return any(x) != any(y) }

// @ ensures result
func ifc() bool { var x *interface{ M(byte) }; var y *interface{ M(uint8) }; return any(x) != any(y) }

// @ ensures result
func arrv() bool { return any([2]byte{1, 2}) != any([2]uint8{1, 2}) }

// @ ensures result
func stv() bool { return any(struct{ B byte }{1}) != any(struct{ B uint8 }{1}) }

// @ ensures result == 1
func sw() int {
	var p *byte
	var x any = p
	switch x.(type) {
	case *uint8:
		return 2
	}
	return 1
}
