// Composed specification exported from verified package rbac (v1).
// Every contract below was machine-verified before export.

assume func (o *rbac.Ownable2Step) TransferOwnershipBy(newOwner address, caller address) error
  requires o != nil && acc(o.owner) && acc(o.pendingOwner)
  ensures  acc(o.owner) && acc(o.pendingOwner)
  ensures  o.owner == old(o.owner)
  ensures  (result == nil) == (caller == old(o.owner) && newOwner != address("") && newOwner.IsValid())
  ensures  result == nil ==> o.pendingOwner == newOwner
  ensures  result != nil ==> o.pendingOwner == old(o.pendingOwner)

assume func (o *rbac.Ownable2Step) AcceptOwnershipBy(caller address) error
  requires o != nil && acc(o.owner) && acc(o.pendingOwner)
  ensures  acc(o.owner) && acc(o.pendingOwner)
  ensures  (result == nil) == (old(o.pendingOwner) != address("") && caller == old(o.pendingOwner))
  ensures  result == nil ==> o.owner == caller && o.pendingOwner == address("")
  ensures  result != nil ==> o.owner == old(o.owner) && o.pendingOwner == old(o.pendingOwner)

assume func (o *rbac.Ownable2Step) DropOwnershipBy(caller address) error
  requires o != nil && acc(o.owner) && acc(o.pendingOwner)
  ensures  acc(o.owner) && acc(o.pendingOwner)
  ensures  (result == nil) == (caller == old(o.owner))
  ensures  result == nil ==> o.owner == address("") && o.pendingOwner == address("")
  ensures  result != nil ==> o.owner == old(o.owner) && o.pendingOwner == old(o.pendingOwner)

assume func (o *rbac.Ownable2Step) Owner() address
  requires o != nil && reads(o.owner, 1/4)
  ensures  reads(o.owner, 1/4) && result == o.owner

assume func (o *rbac.Ownable2Step) PendingOwner() address
  requires o != nil && reads(o.pendingOwner, 1/4)
  ensures  reads(o.pendingOwner, 1/4) && result == o.pendingOwner

assume func (o *rbac.Ownable2Step) IsOwner(caller address) bool
  requires o != nil && reads(o.owner, 1/4)
  ensures  reads(o.owner, 1/4) && result == (o.owner == caller)

assume func (o *rbac.Ownable2Step) IsPendingOwner(caller address) bool
  requires o != nil && reads(o.pendingOwner, 1/4)
  ensures  reads(o.pendingOwner, 1/4) && result == (o.pendingOwner == caller)

assume func rbac.NewRBACWithAddress(addr address) *rbac.RBAC
  ensures  result != nil && acc(result.ownable) && acc(result.roles)
  ensures  result.ownable != nil && acc(result.ownable.owner) && acc(result.ownable.pendingOwner)
  ensures  result.ownable.owner == addr && result.ownable.pendingOwner == address("")
  ensures  forall k string :: {has(result.roles, k)} !has(result.roles, k)

assume func (rb *rbac.RBAC) IsAuthorized(roleName string, addr address) bool
  requires rb != nil && reads(rb.roles, 1/2)
  requires forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
  requires forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && reads(rb.roles[k].address, 1/2)
  ensures  reads(rb.roles, 1/2)
  ensures  forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
  ensures  forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && reads(rb.roles[k].address, 1/2)
  ensures  result == (has(rb.roles, roleName) && rb.roles[roleName].address == addr)

assume func (rb *rbac.RBAC) RegisterRole(roleName string, addr address) error
  requires rb != nil && acc(rb.roles)
  requires forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
  requires forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && acc(rb.roles[k].name) && acc(rb.roles[k].address)
  ensures  acc(rb.roles)
  ensures  forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
  ensures  forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && acc(rb.roles[k].name) && acc(rb.roles[k].address)
  ensures  (result == nil) == (strings.TrimSpace(roleName) != "" && !old(has(rb.roles, strings.TrimSpace(roleName))))
  ensures  result == nil ==> has(rb.roles, strings.TrimSpace(roleName)) && rb.roles[strings.TrimSpace(roleName)].address == addr
  ensures  result == nil ==> (forall k string :: {has(rb.roles, k)} k != strings.TrimSpace(roleName) ==> has(rb.roles, k) == old(has(rb.roles, k)) && (has(rb.roles, k) ==> rb.roles[k] == old(rb.roles[k]) && rb.roles[k].address == old(rb.roles[k].address)))
  ensures  result != nil ==> (forall k string :: {has(rb.roles, k)} has(rb.roles, k) == old(has(rb.roles, k)) && (has(rb.roles, k) ==> rb.roles[k] == old(rb.roles[k]) && rb.roles[k].address == old(rb.roles[k].address)))

assume func (rb *rbac.RBAC) UpdateRoleAddress(roleName string, addr address) error
  requires rb != nil && reads(rb.roles, 1/2)
  requires forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
  requires forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && acc(rb.roles[k].address)
  ensures  reads(rb.roles, 1/2)
  ensures  forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
  ensures  forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && acc(rb.roles[k].address)
  ensures  (result == nil) == (strings.TrimSpace(roleName) != "" && has(rb.roles, strings.TrimSpace(roleName)) && addr != address("") && addr.IsValid())
  ensures  result == nil ==> rb.roles[strings.TrimSpace(roleName)].address == addr
  ensures  result == nil ==> (forall k string :: {has(rb.roles, k)} has(rb.roles, k) && old(has(rb.roles, k)) && k != strings.TrimSpace(roleName) ==> rb.roles[k].address == old(rb.roles[k].address))
  ensures  result != nil ==> (forall k string :: {has(rb.roles, k)} has(rb.roles, k) && old(has(rb.roles, k)) ==> rb.roles[k].address == old(rb.roles[k].address))

assume func (rb *rbac.RBAC) RemoveRole(roleName string) error
  requires rb != nil && acc(rb.roles)
  requires forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
  requires forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && acc(rb.roles[k].name) && acc(rb.roles[k].address)
  ensures  acc(rb.roles)
  ensures  forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
  ensures  forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && acc(rb.roles[k].name) && acc(rb.roles[k].address)
  ensures  isSysName(strings.TrimSpace(roleName)) ==> result != nil
  ensures  (result == nil) == (strings.TrimSpace(roleName) != "" && old(has(rb.roles, strings.TrimSpace(roleName))) && !isSysName(strings.TrimSpace(roleName)))
  ensures  result == nil ==> !has(rb.roles, strings.TrimSpace(roleName))
  ensures  result == nil ==> (forall k string :: {has(rb.roles, k)} k != strings.TrimSpace(roleName) ==> has(rb.roles, k) == old(has(rb.roles, k)) && (has(rb.roles, k) ==> rb.roles[k] == old(rb.roles[k])))
  ensures  result != nil ==> (forall k string :: {has(rb.roles, k)} has(rb.roles, k) == old(has(rb.roles, k)) && (has(rb.roles, k) ==> rb.roles[k] == old(rb.roles[k])))

assume func (rb *rbac.RBAC) GetAllRoleAddresses() map[string]address
  requires rb != nil && reads(rb.roles, 1/2)
  requires forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
  requires forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && reads(rb.roles[k].address, 1/2)
  ensures  reads(rb.roles, 1/2)
  ensures  forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
  ensures  forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && reads(rb.roles[k].address, 1/2)
  ensures  result != nil && acc(result)

assume func (rb *rbac.RBAC) GetRoleAddress(roleName string) (address, error)
  requires rb != nil && reads(rb.roles, 1/2)
  requires forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
  requires forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && reads(rb.roles[k].address, 1/2)
  ensures  reads(rb.roles, 1/2)
  ensures  forall k1 string :: {has(rb.roles, k1)} (forall k2 string :: {has(rb.roles, k2)} has(rb.roles, k1) && has(rb.roles, k2) && rb.roles[k1] == rb.roles[k2] ==> k1 == k2)
  ensures  forall k string :: {has(rb.roles, k)} has(rb.roles, k) ==> rb.roles[k] != nil && reads(rb.roles[k].address, 1/2)
  ensures  (res1 == nil) == has(rb.roles, roleName)
  ensures  res1 == nil ==> res0 == rb.roles[roleName].address
  ensures  res1 != nil ==> res0 == address("")

assume func (rb *rbac.RBAC) Owner() address
  requires rb != nil && reads(rb.ownable, 1/2) && rb.ownable != nil && reads(rb.ownable.owner, 1/4)
  ensures  reads(rb.ownable, 1/2) && rb.ownable != nil && reads(rb.ownable.owner, 1/4)
  ensures  result == rb.ownable.owner

assume func (rb *rbac.RBAC) PendingOwner() address
  requires rb != nil && reads(rb.ownable, 1/2) && rb.ownable != nil && reads(rb.ownable.pendingOwner, 1/4)
  ensures  reads(rb.ownable, 1/2) && rb.ownable != nil && reads(rb.ownable.pendingOwner, 1/4)
  ensures  result == rb.ownable.pendingOwner

assume func (rb *rbac.RBAC) AcceptOwnershipBy(addr address) error
  requires rb != nil && reads(rb.ownable, 1/2) && rb.ownable != nil && acc(rb.ownable.owner) && acc(rb.ownable.pendingOwner)
  ensures  reads(rb.ownable, 1/2) && rb.ownable != nil && acc(rb.ownable.owner) && acc(rb.ownable.pendingOwner)
  ensures  (result == nil) == (old(rb.ownable.pendingOwner) != address("") && addr == old(rb.ownable.pendingOwner))
  ensures  result == nil ==> rb.ownable.owner == addr && rb.ownable.pendingOwner == address("")
  ensures  result != nil ==> rb.ownable.owner == old(rb.ownable.owner) && rb.ownable.pendingOwner == old(rb.ownable.pendingOwner)

assume func (rb *rbac.RBAC) DropOwnershipBy(addr address) error
  requires rb != nil && reads(rb.ownable, 1/2) && rb.ownable != nil && acc(rb.ownable.owner) && acc(rb.ownable.pendingOwner)
  ensures  reads(rb.ownable, 1/2) && rb.ownable != nil && acc(rb.ownable.owner) && acc(rb.ownable.pendingOwner)
  ensures  (result == nil) == (addr == old(rb.ownable.owner))
  ensures  result == nil ==> rb.ownable.owner == address("") && rb.ownable.pendingOwner == address("")
  ensures  result != nil ==> rb.ownable.owner == old(rb.ownable.owner) && rb.ownable.pendingOwner == old(rb.ownable.pendingOwner)

assume func (rb *rbac.RBAC) TransferOwnershipBy(newOwner address, caller address) error
  requires rb != nil && reads(rb.ownable, 1/2) && rb.ownable != nil && acc(rb.ownable.owner) && acc(rb.ownable.pendingOwner)
  ensures  reads(rb.ownable, 1/2) && rb.ownable != nil && acc(rb.ownable.owner) && acc(rb.ownable.pendingOwner)
  ensures  rb.ownable.owner == old(rb.ownable.owner)
  ensures  (result == nil) == (caller == old(rb.ownable.owner) && newOwner != address("") && newOwner.IsValid())
  ensures  result == nil ==> rb.ownable.pendingOwner == newOwner
  ensures  result != nil ==> rb.ownable.pendingOwner == old(rb.ownable.pendingOwner)

assume func rbac.NewRole(roleName string, addr address) *rbac.Role
  ensures  result != nil && acc(result.name) && acc(result.address)
  ensures  result.name == roleName && result.address == addr

assume func (r *rbac.Role) Name() string
  requires r != nil && reads(r.name, 1/4)
  ensures  reads(r.name, 1/4) && result == r.name

assume func (r *rbac.Role) Address() address
  requires r != nil && reads(r.address, 1/4)
  ensures  reads(r.address, 1/4) && result == r.address

assume func (r *rbac.Role) IsEmpty() bool
  requires r != nil && reads(r.address, 1/4)
  ensures  reads(r.address, 1/4) && result == (r.address == address(""))

assume func (r *rbac.Role) IsAuthorized(addr address) bool
  requires r != nil && reads(r.address, 1/4)
  ensures  reads(r.address, 1/4) && result == (r.address == addr)

assume func (r rbac.SystemRole) String() string
  ensures  isSysName(string(r)) ==> result == string(r)
  ensures  !isSysName(string(r)) ==> result == "Unknown"

assume func rbac.IsSystemRole(roleName string) bool
  ensures  result == isSysName(roleName)

