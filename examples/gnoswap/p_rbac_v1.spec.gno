// Sidecar formal specification for gno.land/p/gnoswap/rbac/v1 (unmodified mainnet GnoSwap).
//
// Proves core security & functional invariants for GnoSwap's 2-step ownership
// and role-based access control library:
//   - Ownable2Step:
//     * TransferOwnershipBy never alters owner; succeeds iff caller == owner
//       and newOwner is non-empty & valid; sets pendingOwner on success and
//       leaves pendingOwner untouched on failure.
//     * AcceptOwnershipBy succeeds iff a pendingOwner exists and caller == pendingOwner;
//       atomically promotes pendingOwner to owner and clears pendingOwner;
//       leaves both untouched on failure.
//     * DropOwnershipBy succeeds iff caller == owner; clears both owner and
//       pendingOwner on success; leaves both untouched on failure.
//   - RBAC:
//     * RegisterRole rejects empty/whitespace names and duplicate roles; on success
//       binds the trimmed name to addr with role.address == addr,
//       preserves all other roles, and never modifies ownable state.
//     * UpdateRoleAddress rejects empty names, missing roles, and empty/invalid
//       addresses; on success updates only that role's address and never modifies ownable.
//     * RemoveRole NEVER removes a reserved system role (isSysName(trimmed) ==> err != nil);
//       deletes non-system roles on success; never modifies ownable.
//     * IsAuthorized / GetRoleAddress match stored roles exactly;
//       GetAllRoleAddresses proves non-nil map ownership and read framing only
//       (NOT element-by-element map equality with rb.roles; returning an empty
//       map still verifies).
package rbac

// @ use "std/strings"

/*@
pure func isSysName(s string) bool {
	s == "admin" || s == "devops" || s == "community_pool" || s == "governance" || s == "gov_staker" || s == "xgns" || s == "pool" || s == "position" || s == "router" || s == "staker" || s == "emission" || s == "launchpad" || s == "protocol_fee"
}
@*/

// @ invariant reads(_systemRoleNames, 1/4)
// @ invariant forall k string :: {has(_systemRoleNames, k)} has(_systemRoleNames, k) == isSysName(k)

// @ ensures result != nil && acc(result.owner) && acc(result.pendingOwner)
// @ ensures result.owner == addr && result.pendingOwner == address("")
func newOwnable2StepWithAddress(addr address) *Ownable2Step

// @ requires o != nil && acc(o.owner) && acc(o.pendingOwner)
// @ ensures  acc(o.owner) && acc(o.pendingOwner)
// @ ensures  o.owner == old(o.owner)
// @ ensures  (result == nil) == (caller == old(o.owner) && newOwner != address("") && newOwner.IsValid())
// @ ensures  result == nil ==> o.pendingOwner == newOwner
// @ ensures  result != nil ==> o.pendingOwner == old(o.pendingOwner)
func (o *Ownable2Step) TransferOwnershipBy(newOwner, caller address) error

// @ requires o != nil && acc(o.owner) && acc(o.pendingOwner)
// @ ensures  acc(o.owner) && acc(o.pendingOwner)
// @ ensures  (result == nil) == (old(o.pendingOwner) != address("") && caller == old(o.pendingOwner))
// @ ensures  result == nil ==> o.owner == caller && o.pendingOwner == address("")
// @ ensures  result != nil ==> o.owner == old(o.owner) && o.pendingOwner == old(o.pendingOwner)
func (o *Ownable2Step) AcceptOwnershipBy(caller address) error

// @ requires o != nil && acc(o.owner) && acc(o.pendingOwner)
// @ ensures  acc(o.owner) && acc(o.pendingOwner)
// @ ensures  (result == nil) == (caller == old(o.owner))
// @ ensures  result == nil ==> o.owner == address("") && o.pendingOwner == address("")
// @ ensures  result != nil ==> o.owner == old(o.owner) && o.pendingOwner == old(o.pendingOwner)
func (o *Ownable2Step) DropOwnershipBy(caller address) error

// @ requires o != nil && reads(o.owner, 1/4)
// @ ensures  reads(o.owner, 1/4) && result == o.owner
func (o *Ownable2Step) Owner() address

// @ requires o != nil && reads(o.pendingOwner, 1/4)
// @ ensures  reads(o.pendingOwner, 1/4) && result == o.pendingOwner
func (o *Ownable2Step) PendingOwner() address

// @ requires o != nil && reads(o.owner, 1/4)
// @ ensures  reads(o.owner, 1/4) && result == (o.owner == caller)
func (o *Ownable2Step) IsOwner(caller address) bool

// @ requires o != nil && reads(o.pendingOwner, 1/4)
// @ ensures  reads(o.pendingOwner, 1/4) && result == (o.pendingOwner == caller)
func (o *Ownable2Step) IsPendingOwner(caller address) bool

// @ ensures result != nil && acc(result.name) && acc(result.address)
// @ ensures result.name == roleName && result.address == addr
func NewRole(roleName string, addr address) *Role

// @ requires r != nil && reads(r.name, 1/4)
// @ ensures  reads(r.name, 1/4) && result == r.name
func (r *Role) Name() string

// @ requires r != nil && reads(r.address, 1/4)
// @ ensures  reads(r.address, 1/4) && result == r.address
func (r *Role) Address() address

// @ requires r != nil && reads(r.address, 1/4)
// @ ensures  reads(r.address, 1/4) && result == (r.address == address(""))
func (r *Role) IsEmpty() bool

// @ requires r != nil && reads(r.address, 1/4)
// @ ensures  reads(r.address, 1/4) && result == (r.address == addr)
func (r *Role) IsAuthorized(addr address) bool

// @ requires r != nil && acc(r.address)
// @ ensures  acc(r.address) && r.address == addr
func (r *Role) setAddress(addr address)

// @ ensures isSysName(string(r)) ==> result == string(r)
// @ ensures !isSysName(string(r)) ==> result == "Unknown"
func (r SystemRole) String() string

// @ ensures result == isSysName(roleName)
func IsSystemRole(roleName string) bool

// @ ensures result != nil && acc(result.ownable) && acc(result.roles)
// @ ensures result.ownable != nil && acc(result.ownable.owner) && acc(result.ownable.pendingOwner)
// @ ensures result.ownable.owner == addr && result.ownable.pendingOwner == address("")
// @ ensures forall k string :: {has(result.roles, k)} !has(result.roles, k)
func NewRBACWithAddress(addr address) *RBAC

// @ requires rb != nil && reads(rb.roles, 1/2)
// @ requires forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
// @ requires forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && reads(rb.roles[k].address, 1/2)
// @ ensures  reads(rb.roles, 1/2)
// @ ensures  forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
// @ ensures  forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && reads(rb.roles[k].address, 1/2)
// @ ensures  result == (has(rb.roles, roleName) && rb.roles[roleName].address == addr)
func (rb *RBAC) IsAuthorized(roleName string, addr address) bool

// @ requires rb != nil && acc(rb.roles)
// @ requires forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
// @ requires forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && acc(rb.roles[k].name) && acc(rb.roles[k].address)
// @ ensures  acc(rb.roles)
// @ ensures  forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
// @ ensures  forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && acc(rb.roles[k].name) && acc(rb.roles[k].address)
// @ ensures  (result == nil) == (strings.TrimSpace(roleName) != "" && !old(has(rb.roles, strings.TrimSpace(roleName))))
// @ ensures  result == nil ==> has(rb.roles, strings.TrimSpace(roleName)) && rb.roles[strings.TrimSpace(roleName)].address == addr
// @ ensures  result == nil ==> (forall k string :: {has(rb.roles, k)} k != strings.TrimSpace(roleName) ==> has(rb.roles, k) == old(has(rb.roles, k)) && (has(rb.roles, k) ==> rb.roles[k] == old(rb.roles[k]) && rb.roles[k].address == old(rb.roles[k].address)))
// @ ensures  result != nil ==> (forall k string :: {has(rb.roles, k)} has(rb.roles, k) == old(has(rb.roles, k)) && (has(rb.roles, k) ==> rb.roles[k] == old(rb.roles[k]) && rb.roles[k].address == old(rb.roles[k].address)))
func (rb *RBAC) RegisterRole(roleName string, addr address) error

// @ requires rb != nil && reads(rb.roles, 1/2)
// @ requires forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
// @ requires forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && acc(rb.roles[k].address)
// @ ensures  reads(rb.roles, 1/2)
// @ ensures  forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
// @ ensures  forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && acc(rb.roles[k].address)
// @ ensures  (result == nil) == (strings.TrimSpace(roleName) != "" && has(rb.roles, strings.TrimSpace(roleName)) && addr != address("") && addr.IsValid())
// @ ensures  result == nil ==> rb.roles[strings.TrimSpace(roleName)].address == addr
// @ ensures  result == nil ==> (forall k string :: {has(rb.roles, k)} has(rb.roles, k) && old(has(rb.roles, k)) && k != strings.TrimSpace(roleName) ==> rb.roles[k].address == old(rb.roles[k].address))
// @ ensures  result != nil ==> (forall k string :: {has(rb.roles, k)} has(rb.roles, k) && old(has(rb.roles, k)) ==> rb.roles[k].address == old(rb.roles[k].address))
func (rb *RBAC) UpdateRoleAddress(roleName string, addr address) error

// @ requires rb != nil && acc(rb.roles)
// @ requires forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
// @ requires forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && acc(rb.roles[k].name) && acc(rb.roles[k].address)
// @ ensures  acc(rb.roles)
// @ ensures  forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
// @ ensures  forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && acc(rb.roles[k].name) && acc(rb.roles[k].address)
// @ ensures  isSysName(strings.TrimSpace(roleName)) ==> result != nil
// @ ensures  (result == nil) == (strings.TrimSpace(roleName) != "" && old(has(rb.roles, strings.TrimSpace(roleName))) && !isSysName(strings.TrimSpace(roleName)))
// @ ensures  result == nil ==> !has(rb.roles, strings.TrimSpace(roleName))
// @ ensures  result == nil ==> (forall k string :: {has(rb.roles, k)} k != strings.TrimSpace(roleName) ==> has(rb.roles, k) == old(has(rb.roles, k)) && (has(rb.roles, k) ==> rb.roles[k] == old(rb.roles[k])))
// @ ensures  result != nil ==> (forall k string :: {has(rb.roles, k)} has(rb.roles, k) == old(has(rb.roles, k)) && (has(rb.roles, k) ==> rb.roles[k] == old(rb.roles[k])))
func (rb *RBAC) RemoveRole(roleName string) error

// @ requires rb != nil && reads(rb.roles, 1/2)
// @ requires forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
// @ requires forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && reads(rb.roles[k].address, 1/2)
// @ ensures  reads(rb.roles, 1/2)
// @ ensures  forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
// @ ensures  forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && reads(rb.roles[k].address, 1/2)
// @ ensures  result != nil && acc(result)
func (rb *RBAC) GetAllRoleAddresses() map[string]address {
	// @ invariant reads(rb.roles, 1/4)
	// @ invariant forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
	// @ invariant forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && reads(rb.roles[k].address, 1/4)
	// @ invariant addresses != nil && acc(addresses)
	for {}
}

// @ requires rb != nil && reads(rb.roles, 1/2)
// @ requires forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
// @ requires forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && reads(rb.roles[k].address, 1/2)
// @ ensures  reads(rb.roles, 1/2)
// @ ensures  forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
// @ ensures  forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && reads(rb.roles[k].address, 1/2)
// @ ensures  (res1 == nil) == has(rb.roles, roleName)
// @ ensures  res1 == nil ==> res0 == rb.roles[roleName].address
// @ ensures  res1 != nil ==> res0 == address("")
func (rb *RBAC) GetRoleAddress(roleName string) (address, error)

// @ requires rb != nil && reads(rb.ownable, 1/2) && rb.ownable != nil && reads(rb.ownable.owner, 1/4)
// @ ensures  reads(rb.ownable, 1/2) && rb.ownable != nil && reads(rb.ownable.owner, 1/4)
// @ ensures  result == rb.ownable.owner
func (rb *RBAC) Owner() address

// @ requires rb != nil && reads(rb.ownable, 1/2) && rb.ownable != nil && reads(rb.ownable.pendingOwner, 1/4)
// @ ensures  reads(rb.ownable, 1/2) && rb.ownable != nil && reads(rb.ownable.pendingOwner, 1/4)
// @ ensures  result == rb.ownable.pendingOwner
func (rb *RBAC) PendingOwner() address

// @ requires rb != nil && reads(rb.ownable, 1/2) && rb.ownable != nil && acc(rb.ownable.owner) && acc(rb.ownable.pendingOwner)
// @ ensures  reads(rb.ownable, 1/2) && rb.ownable != nil && acc(rb.ownable.owner) && acc(rb.ownable.pendingOwner)
// @ ensures  (result == nil) == (old(rb.ownable.pendingOwner) != address("") && addr == old(rb.ownable.pendingOwner))
// @ ensures  result == nil ==> rb.ownable.owner == addr && rb.ownable.pendingOwner == address("")
// @ ensures  result != nil ==> rb.ownable.owner == old(rb.ownable.owner) && rb.ownable.pendingOwner == old(rb.ownable.pendingOwner)
func (rb *RBAC) AcceptOwnershipBy(addr address) error

// @ requires rb != nil && reads(rb.ownable, 1/2) && rb.ownable != nil && acc(rb.ownable.owner) && acc(rb.ownable.pendingOwner)
// @ ensures  reads(rb.ownable, 1/2) && rb.ownable != nil && acc(rb.ownable.owner) && acc(rb.ownable.pendingOwner)
// @ ensures  (result == nil) == (addr == old(rb.ownable.owner))
// @ ensures  result == nil ==> rb.ownable.owner == address("") && rb.ownable.pendingOwner == address("")
// @ ensures  result != nil ==> rb.ownable.owner == old(rb.ownable.owner) && rb.ownable.pendingOwner == old(rb.ownable.pendingOwner)
func (rb *RBAC) DropOwnershipBy(addr address) error

// @ requires rb != nil && reads(rb.ownable, 1/2) && rb.ownable != nil && acc(rb.ownable.owner) && acc(rb.ownable.pendingOwner)
// @ ensures  reads(rb.ownable, 1/2) && rb.ownable != nil && acc(rb.ownable.owner) && acc(rb.ownable.pendingOwner)
// @ ensures  rb.ownable.owner == old(rb.ownable.owner)
// @ ensures  (result == nil) == (caller == old(rb.ownable.owner) && newOwner != address("") && newOwner.IsValid())
// @ ensures  result == nil ==> rb.ownable.pendingOwner == newOwner
// @ ensures  result != nil ==> rb.ownable.pendingOwner == old(rb.ownable.pendingOwner)
func (rb *RBAC) TransferOwnershipBy(newOwner, caller address) error

// @ requires rb != nil && reads(rb.roles, 1/4)
// @ ensures  reads(rb.roles, 1/4) && result == has(rb.roles, name)
func (rb *RBAC) existsRole(name string) bool
