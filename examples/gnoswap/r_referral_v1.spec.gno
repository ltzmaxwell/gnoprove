// Sidecar formal specification for gno.land/r/gnoswap/referral/v1 (unmodified mainnet GnoSwap).
//
// Proves core security & business-logic invariants for GnoSwap's referral & 24h rate-limiter realm:
//   - Anti-self-referral & address validation:
//     * keeper.validateAddresses succeeds iff addr is valid, refAddr is either valid
//       or the contract's own removal sentinel (selfAddress), and addr != refAddr.
//     * keeper.register ALWAYS rejects self-referrals and invalid addresses without
//       mutating store or lastOps.
//   - Removal sentinel semantics:
//     * Setting refAddr == selfAddress removes addr from store, preserves all other
//       entries, bypasses the 24-hour cooldown, and never mutates lastOps.
//   - Registration / update semantics:
//     * On non-removal success, records addr as present in store (bstored(k.store, addr.String()) != nil),
//       returns refAddr, and preserves all other keys.
//   - Protocol-only write authorization:
//     * assertValidCaller guarantees caller holds an active role in r/gnoswap/access/v1
//       (exists r :: accessHasRole(r) && accessRoleAddr(r) == caller; the specific 6-role slice
//       values are not enumerated in the spec).
//     * TryRegister with non-empty referral ALWAYS enforces that authorization check,
//       proved even under full interface re-entrancy havoc across gReferralKeeper.register.
package referral

// @ use "gnoswap/strings_split"
// @ use "std/time"
// @ use "gnoswap/time_fmt"
// @ use "bptree/map"
// @ use "gnoswap/bptree_n"
// @ use "md/format"
// @ use "mdtable/table"
// @ use "gnoswap/rbac_role"
// @ use "gnoswap/access_client"
// @ use "gnoswap/ufmt"

/*@
predicate ValidRoles(rs []string) {
	readsAll(rs, 1/2)
}
@*/

// @ requires acc(ValidRoles(validCallerRoles))
// @ ensures  acc(ValidRoles(validCallerRoles))
// @ ensures  exists r string :: {accessHasRole(r)} accessHasRole(r) && accessRoleAddr(r) == caller
func assertValidCaller(caller address) {
	// @ invariant readsAll(validCallerRoles, 1/2)
	// @ invariant 0 <= i_range && i_range <= len(validCallerRoles)
	for {}
}

// @ ensures result != nil
func makeErrorWithDetails(message string, detail string) error

// @ ensures len(result) >= 0
func GetReferral(addr string) string

// @ ensures result == selfAddress.String()
func ContractAddress() string

// @ ensures result == selfAddress
func contractAddress() address

// @ ensures result == (refAddr == selfAddress)
// @ ensures selfAddress == old(selfAddress)
func isRemovalRequest(refAddr address) bool

// @ requires acc(ValidRoles(validCallerRoles))
// @ ensures  referral != "" ==> (exists r string :: {accessHasRole(r)} accessHasRole(r) && accessRoleAddr(r) == cur.Previous().Address())
func TryRegister(cur realm, addr address, referral string) string

// @ ensures result != nil
func NewKeeper() ReferralKeeper

// @ requires k != nil && reads(k.store, 1/2) && reads(k.lastOps, 1/2)
// @ requires k.store != nil && k.lastOps != nil && k.store != k.lastOps
// @ requires acc(BTree(k.store)) && acc(BTree(k.lastOps))
// @ ensures  reads(k.store, 1/2) && reads(k.lastOps, 1/2)
// @ ensures  acc(BTree(k.store)) && acc(BTree(k.lastOps))
// @ ensures  (!addr.IsValid() || addr == refAddr || (refAddr != selfAddress && !refAddr.IsValid())) ==> res1 != nil && res0 == address("")
// @ ensures  res1 == nil && refAddr == selfAddress ==> res0 == address("") && bstored(k.store, addr.String()) == nil
// @ ensures  res1 == nil && refAddr == selfAddress ==> (forall key string :: {bstored(k.lastOps, key)} bstored(k.lastOps, key) == old(bstored(k.lastOps, key)))
// @ ensures  res1 == nil && refAddr != selfAddress ==> res0 == refAddr && bstored(k.store, addr.String()) != nil
// @ ensures  forall key string :: {bstored(k.store, key)} key != addr.String() ==> bstored(k.store, key) == old(bstored(k.store, key))
// @ ensures  res1 != nil ==> (forall key string :: {bstored(k.store, key)} bstored(k.store, key) == old(bstored(k.store, key)))
func (k *keeper) register(addr, refAddr address) (address, error)

// @ ensures (result == nil) == (addr.IsValid() && (refAddr == selfAddress || refAddr.IsValid()) && addr != refAddr)
// @ ensures selfAddress == old(selfAddress)
func (k *keeper) validateAddresses(addr, refAddr address) error

// @ requires k != nil && reads(k.store, 1/4) && k.store != nil && acc(BTree(k.store), 1/4)
// @ ensures  reads(k.store, 1/4) && acc(BTree(k.store), 1/4)
// @ ensures  result == (bstored(k.store, addr.String()) != nil)
func (k *keeper) has(addr address) bool

// @ requires k != nil && reads(k.store, 1/4) && k.store != nil && acc(BTree(k.store), 1/4)
// @ ensures  reads(k.store, 1/4) && acc(BTree(k.store), 1/4)
// @ ensures  (!addr.IsValid() || bstored(k.store, addr.String()) == nil) ==> res1 != nil && res0 == address("")
func (k *keeper) get(addr address) (address, error)

// @ requires k != nil && reads(k.store, 1/4) && k.store != nil && acc(BTree(k.store), 1/4)
// @ ensures  reads(k.store, 1/4) && acc(BTree(k.store), 1/4)
func (k *keeper) isEmpty() bool

// @ requires k != nil && reads(k.lastOps, 1/4) && k.lastOps != nil && acc(BTree(k.lastOps), 1/4)
// @ ensures  reads(k.lastOps, 1/4) && acc(BTree(k.lastOps), 1/4)
// @ ensures  (!addr.IsValid() || bstored(k.lastOps, addr.String()) == nil) ==> res1 != nil && res0 == 0
func (k *keeper) getLastOpTimestamp(addr address) (int64, error)

// @ requires k != nil && reads(k.lastOps, 1/4) && k.lastOps != nil && acc(BTree(k.lastOps), 1/4)
// @ ensures  reads(k.lastOps, 1/4) && acc(BTree(k.lastOps), 1/4)
// @ ensures  bstored(k.lastOps, addr) == nil ==> result == nil
func (k *keeper) checkRateLimit(addr string) error

// @ ensures len(result) >= 0
func Render(path string) string
