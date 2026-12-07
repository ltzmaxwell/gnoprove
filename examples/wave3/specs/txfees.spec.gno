package txfees

// @ use "chain/banker"
// @ use "std/address"
// @ use "std/chain"
// @ use "std/realm"
// @ use "std/strings"

// @ requires acc(Bank(), wildcard)
// @ ensures  acc(Bank(), wildcard) && len(result) > 0
func Render(cur realm, _ string) string
