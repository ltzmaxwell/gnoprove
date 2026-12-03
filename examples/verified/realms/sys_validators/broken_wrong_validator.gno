// PKGPATH: gno.land/r/sys/validators/v0
package validators

import "gno.land/p/sys/validators/v0"

//@ preserves ownsAll(set)
//@ ensures   result.Address == addr
func GetValidator(set []validators.Validator, addr address) validators.Validator {
	// BUG: returns first validator without checking v.Address == addr!
	for _, v := range set {
		return v
	}
	panic("validator not found")
}
