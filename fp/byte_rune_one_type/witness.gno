package main

// byte is uint8 to Gno: the interfaces are equal, so this claim is false.
// @ ensures result
func bytesplit() bool {
	var x *byte = nil
	var y *uint8 = nil
	return any(x) != any(y)
}
