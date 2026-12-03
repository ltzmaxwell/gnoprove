// PKGPATH: gno.land/r/gnoprove/verified/ownabletreasury
package ownabletreasury

import (
	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/ownable/v0"
)

// @ use "ownable/owner"
// @ use "avl/ledger"

// @ invariant (admin != nil ==> Owned(admin)) && allocations != nil && totalAllocated == sum(allocations) && 0 <= totalAllocated && totalAllocated <= 9223372036854775807
var (
	admin          *ownable.Ownable
	allocations    = avl.NewTree()
	totalAllocated int
)

func init() {
	admin = ownable.NewWithAddress("g125em6arxsnj49vx35f0n0z34putv5ty3376fg5")
}

// @ ensures admin != nil && callerOf(cur) == ownerOf(admin)
// @ ensures totalAllocated == old(totalAllocated) + amount
func Grant(cur realm, recipient string, amount int) {
	// BUG: missing admin.OwnedBy(cur.Previous().Address()) check!
	if admin == nil {
		panic("uninitialized")
	}
	if amount <= 0 {
		panic("amount must be positive")
	}
	if amount > 9223372036854775807-totalAllocated {
		panic("allocation overflow")
	}
	prev := 0
	if v := allocations.Get(recipient); v != nil {
		prev = int(v.(int64))
	}
	allocations.Set(recipient, int64(prev+amount))
	totalAllocated += amount
}
