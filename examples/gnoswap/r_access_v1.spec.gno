// Sidecar formal specification for gno.land/r/gnoswap/access/v1 (unmodified mainnet GnoSwap).
//
// Proves core security & authorization invariants for GnoSwap's central access-control realm:
//   - Realm-wide invariants (established by init(), preserved by every entry point):
//     * roleAddresses is always initialized (non-nil)
//     * No empty role key ("") ever exists in roleAddresses
//     * Every stored role maps to a non-empty, syntactically valid address
//   - RBAC-only state mutation:
//     * SetRoleAddress and RemoveRole ALWAYS panic unless cur.Previous().Address()
//       equals chain.PackageAddress("gno.land/r/gnoswap/rbac/v1")
//     * Exact map transitions on SetRoleAddress / RemoveRole (all other roles preserved)
//   - Authorization guard soundness:
//     * Every AssertIs* / AssertHasAnyRole / AssertIsRlmCurrent / AssertIsValidAddress
//       guarantees its exact security postcondition on normal return and never mutates state.
package access

// @ use "std/strings"
// @ use "gnoswap/rbac_role"
// @ use "gnoswap/ufmt"

// @ invariant roleAddresses != nil
// @ invariant !has(roleAddresses, "")
// @ invariant forall k string :: {has(roleAddresses, k)} has(roleAddresses, k) ==> roleAddresses[k] != address("") && roleAddresses[k].IsValid()

// @ ensures !has(roleAddresses, "")
func init()

// @ ensures cur.Previous().Address() == chain.PackageAddress("gno.land/r/gnoswap/rbac/v1")
// @ ensures strings.TrimSpace(roleName) != ""
// @ ensures roleAddress != address("") && roleAddress.IsValid()
// @ ensures has(roleAddresses, strings.TrimSpace(roleName)) && roleAddresses[strings.TrimSpace(roleName)] == roleAddress
// @ ensures forall k string :: {has(roleAddresses, k)} k != strings.TrimSpace(roleName) ==> has(roleAddresses, k) == old(has(roleAddresses, k)) && (has(roleAddresses, k) ==> roleAddresses[k] == old(roleAddresses[k]))
func SetRoleAddress(cur realm, roleName string, roleAddress address)

// @ requires roleAddresses != nil
// @ requires !has(roleAddresses, "")
// @ requires forall k string :: {has(roleAddresses, k)} has(roleAddresses, k) ==> roleAddresses[k] != address("") && roleAddresses[k].IsValid()
// @ ensures  roleAddresses != nil
// @ ensures  !has(roleAddresses, "")
// @ ensures  forall k string :: {has(roleAddresses, k)} has(roleAddresses, k) ==> roleAddresses[k] != address("") && roleAddresses[k].IsValid()
// @ ensures  strings.TrimSpace(roleName) != ""
// @ ensures  (result == nil) == (roleAddress != address("") && roleAddress.IsValid())
// @ ensures  result == nil ==> has(roleAddresses, strings.TrimSpace(roleName)) && roleAddresses[strings.TrimSpace(roleName)] == roleAddress
// @ ensures  result == nil ==> (forall k string :: {has(roleAddresses, k)} k != strings.TrimSpace(roleName) ==> has(roleAddresses, k) == old(has(roleAddresses, k)) && (has(roleAddresses, k) ==> roleAddresses[k] == old(roleAddresses[k])))
// @ ensures  result != nil ==> (forall k string :: {has(roleAddresses, k)} has(roleAddresses, k) == old(has(roleAddresses, k)) && (has(roleAddresses, k) ==> roleAddresses[k] == old(roleAddresses[k])))
func setRoleAddress(roleName string, roleAddress address) error

// @ ensures cur.Previous().Address() == chain.PackageAddress("gno.land/r/gnoswap/rbac/v1")
// @ ensures strings.TrimSpace(roleName) != ""
// @ ensures old(has(roleAddresses, strings.TrimSpace(roleName)))
// @ ensures !has(roleAddresses, strings.TrimSpace(roleName))
// @ ensures forall k string :: {has(roleAddresses, k)} k != strings.TrimSpace(roleName) ==> has(roleAddresses, k) == old(has(roleAddresses, k)) && (has(roleAddresses, k) ==> roleAddresses[k] == old(roleAddresses[k]))
func RemoveRole(cur realm, roleName string)

// @ ensures result == (has(roleAddresses, strings.TrimSpace(role)) && roleAddresses[strings.TrimSpace(role)] == caller)
// @ ensures forall k string :: {has(roleAddresses, k)} has(roleAddresses, k) == old(has(roleAddresses, k)) && (has(roleAddresses, k) ==> roleAddresses[k] == old(roleAddresses[k]))
func IsAuthorized(role string, caller address) bool

// @ ensures res1 == has(roleAddresses, strings.TrimSpace(role))
// @ ensures res1 ==> res0 == roleAddresses[strings.TrimSpace(role)]
// @ ensures !res1 ==> res0 == address("")
// @ ensures forall k string :: {has(roleAddresses, k)} has(roleAddresses, k) == old(has(roleAddresses, k)) && (has(roleAddresses, k) ==> roleAddresses[k] == old(roleAddresses[k]))
func GetAddress(role string) (address, bool)

// @ ensures result != nil && acc(result)
// @ ensures forall k string :: {has(roleAddresses, k)} has(roleAddresses, k) == old(has(roleAddresses, k)) && (has(roleAddresses, k) ==> roleAddresses[k] == old(roleAddresses[k]))
func GetRoleAddresses() map[string]address {
	// @ invariant roleAddresses != nil
	// @ invariant !has(roleAddresses, "")
	// @ invariant forall k string :: {has(roleAddresses, k)} has(roleAddresses, k) ==> roleAddresses[k] != address("") && roleAddresses[k].IsValid()
	// @ invariant forall k string :: {has(roleAddresses, k)} has(roleAddresses, k) == old(has(roleAddresses, k)) && (has(roleAddresses, k) ==> roleAddresses[k] == old(roleAddresses[k]))
	// @ invariant addresses != nil && acc(addresses)
	for {}
}

// @ ensures has(roleAddresses, strings.TrimSpace(strings.TrimSpace(role))) && result == roleAddresses[strings.TrimSpace(strings.TrimSpace(role))]
// @ ensures forall k string :: {has(roleAddresses, k)} has(roleAddresses, k) == old(has(roleAddresses, k)) && (has(roleAddresses, k) ==> roleAddresses[k] == old(roleAddresses[k]))
func MustGetAddress(role string) address

// @ ensures rlm.IsCurrent()
func AssertIsRlmCurrent(_ int, rlm realm)

// @ ensures (has(roleAddresses, "admin") && roleAddresses["admin"] == caller) || (has(roleAddresses, "governance") && roleAddresses["governance"] == caller)
func AssertIsAdminOrGovernance(caller address)

// @ ensures has(roleAddresses, "admin") && roleAddresses["admin"] == caller
func AssertIsAdmin(caller address)

// @ ensures has(roleAddresses, "governance") && roleAddresses["governance"] == caller
func AssertIsGovernance(caller address)

// @ ensures has(roleAddresses, "gov_staker") && roleAddresses["gov_staker"] == caller
func AssertIsGovStaker(caller address)

// @ ensures has(roleAddresses, "router") && roleAddresses["router"] == caller
func AssertIsRouter(caller address)

// @ ensures has(roleAddresses, "pool") && roleAddresses["pool"] == caller
func AssertIsPool(caller address)

// @ ensures has(roleAddresses, "position") && roleAddresses["position"] == caller
func AssertIsPosition(caller address)

// @ ensures has(roleAddresses, "staker") && roleAddresses["staker"] == caller
func AssertIsStaker(caller address)

// @ ensures has(roleAddresses, "launchpad") && roleAddresses["launchpad"] == caller
func AssertIsLaunchpad(caller address)

// @ ensures has(roleAddresses, "emission") && roleAddresses["emission"] == caller
func AssertIsEmission(caller address)

// @ ensures has(roleAddresses, "protocol_fee") && roleAddresses["protocol_fee"] == caller
func AssertIsProtocolFee(caller address)

// @ ensures has(roleAddresses, "xgns") && roleAddresses["xgns"] == caller
func AssertIsGovXGNS(caller address)

// @ ensures has(roleAddresses, strings.TrimSpace(roleName)) && roleAddresses[strings.TrimSpace(roleName)] == caller
func AssertIsAuthorized(roleName string, caller address)

// @ requires readsAll(roleNames, 3/4)
// @ ensures  readsAll(roleNames, 1/2)
// @ ensures  exists i int :: {view(roleNames)[i]} 0 <= i && i < len(roleNames) && has(roleAddresses, strings.TrimSpace(view(roleNames)[i])) && roleAddresses[strings.TrimSpace(view(roleNames)[i])] == caller
func AssertHasAnyRole(caller address, roleNames ...string) {
	// @ invariant roleAddresses != nil
	// @ invariant !has(roleAddresses, "")
	// @ invariant forall k string :: {has(roleAddresses, k)} has(roleAddresses, k) ==> roleAddresses[k] != address("") && roleAddresses[k].IsValid()
	// @ invariant readsAll(roleNames, 1/2)
	// @ invariant 0 <= i_range && i_range <= len(roleNames)
	// @ invariant i_range < len(roleNames) ==> view(roleNames)[i_range] == roleNames[i_range]
	for {}
}

// @ ensures addr.IsValid()
func AssertIsValidAddress(addr address)

// @ ensures caller == chain.PackageAddress("gno.land/r/gnoswap/rbac/v1")
func assertIsRBAC(caller address)
