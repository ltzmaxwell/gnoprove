package vaddr

// @ use "std/address"

// (address).String has a value receiver of a basic kind: not a write.
// @ nopanic
func Key(owner, operator address) string {
	return owner.String() + ":" + operator.String()
}
