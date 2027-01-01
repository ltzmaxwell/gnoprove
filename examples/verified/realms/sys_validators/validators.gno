// PKGPATH: gno.land/r/sys/validators/v0
// Verified validator-set lookup & voting-power summation helpers extracted from
// gno.land/r/sys/validators/v0/validators.gno (GNO_COMMIT 7c0d7e340).
package validators

import "gno.land/p/sys/validators/v0"

const maxUint64 = 18446744073709551615

// IsValidator returns true if addr is present in set.
//@ preserves ownsAll(set)
func IsValidator(set []validators.Validator, addr address) bool {
	for _, v := range set {
		if v.Address == addr {
			return true
		}
	}
	return false
}

// GetValidator returns the validator with the given address from set;
// panics if absent.
//@ preserves ownsAll(set)
//@ ensures   result.Address == addr
func GetValidator(set []validators.Validator, addr address) validators.Validator {
	for _, v := range set {
		if v.Address == addr {
			return v
		}
	}
	panic("validator not found")
}

// TotalVotingPower sums validator voting powers; panics on 64-bit overflow.
//@ preserves ownsAll(set)
//@ ensures   len(set) == 0 ==> result == 0
func TotalVotingPower(set []validators.Validator) uint64 {
	var total uint64 = 0
	//@ invariant len(set) == 0 ==> total == 0
	for i := range set {
		v := set[i]
		if v.VotingPower > maxUint64-total {
			panic("voting power overflow")
		}
		total += v.VotingPower
	}
	return total
}
