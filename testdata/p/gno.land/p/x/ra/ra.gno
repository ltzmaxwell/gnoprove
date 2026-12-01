package ra

import "gno.land/p/x/rb"

// Read has a value-only signature, but reads rb's mutable global: no pure
// contract is declared, so signature inference must not freeze it.
func Read() int { return rb.ReadN() }
