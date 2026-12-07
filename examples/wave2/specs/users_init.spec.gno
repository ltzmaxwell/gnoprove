package init

// @ use "chain/runtime"

// @ ensures true
func Bootstrap(cur realm)

// @ ensures runtime.ChainHeight() == 0
func RegisterUser(cur realm, name string, addr address)
