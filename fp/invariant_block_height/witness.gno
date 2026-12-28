package ibh

import "chain/runtime"

// @ use "chain/runtime"

// @ invariant last == 0 || last == runtime.ChainHeight()
var last int64

func Touch(cur realm) { last = runtime.ChainHeight() }

// @ ensures result
func Fresh() bool { return last == 0 || last == runtime.ChainHeight() }
