package inwc

import "chain/runtime/unsafe"

// @ use "std/realm"

// @ invariant a == originCaller()
var a address

func init() { a = unsafe.OriginCaller() }

// @ ensures result
func Mine() bool { return unsafe.OriginCaller() == a }
