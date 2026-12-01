package groups

// Verbatim from gno.land/p/nt/groups/v0 (group.gno, role.gno, readonly.gno)
// but for `// @` lines. Proved: a member is in a group at most once -- Add
// counts an address only when it was not there, Remove takes it out, and the
// read-only views read and cannot write. Left out: the walks (Iterate, HasAny,
// TotalSize, IterateAll, visitDistinct, RolesContaining, RemoveFromAll,
// IterateRoles and the views' walks).
// @ use "addrset/set"
// @ use "bptree/map"

import (
	"errors"
	"gno.land/p/moul/addrset/v0"
	"gno.land/p/nt/bptree/v0"
)



var (
	ErrRoleExists = errors.New("role already exists")
	ErrEmptyName  = errors.New("role name is required")
)

// Group is a container with a base address set plus a registry of named
// Roles. The zero value is not usable; construct with NewGroup.
//
// # Security
//
// A Group, and the *Role values it hands out, are meant to be allocated and
// held by the consuming realm. Three rules apply at realm boundaries:
//
//  1. Do not ACCEPT a *Group or *Role from an external/untrusted caller —
//     subsequent mutations would route to the allocating (attacker)
//     realm's authority, and a poisoned Group could cause DoS or
//     unexpected state.
//
//  2. Do not RETURN a *Group or *Role from any method or function callable
//     by untrusted realms. Return *ReadonlyGroup or *ReadonlyRole instead.
//
//  3. Do not TRUST a *ReadonlyGroup or *ReadonlyRole received from an
//     untrusted caller — it is a live handle over the sender's data, not a
//     snapshot; the contents are attacker-controlled and can change between
//     reads.
//
// Both directions matter: exposing a *Group to attacker code is as
// dangerous as accepting one. The Readonly() views are the only safe
// handles to cross a realm boundary.
type Group struct {
	base  *addrset.Set
	roles *bptree.BPTree // name -> *Role
}

// NewGroup constructs an empty group.
// @ ensures owns(result.base) && owns(result.roles) && owns(BTree(result.roles))
func NewGroup() *Group {
	return &Group{
		base:  &addrset.Set{},
		roles: bptree.NewBPTree32(),
	}
}

// --- Base set ---
//
// All base methods operate ONLY on the base set; roles are never consulted.
// Use the aggregated forms (HasAny, TotalSize, IterateAll, RemoveFromAll)
// for views across base + roles.

// Add inserts addr into the base set. Returns true if newly added.
// @ requires reads(g.base) && owns(ASet(g.base))
// @ ensures  reads(g.base) && owns(ASet(g.base))
// @ ensures  amember(g.base, addr) && added == !old(amember(g.base, addr))
// @ ensures  asize(g.base) == old(asize(g.base)) + ite(added, 1, 0)
func (g *Group) Add(addr address) (added bool) {
	return g.base.Add(addr)
}

// Remove deletes addr from the base set. Returns true if it was present.
// @ requires reads(g.base) && owns(ASet(g.base))
// @ ensures  reads(g.base) && owns(ASet(g.base))
// @ ensures  !amember(g.base, addr) && removed == old(amember(g.base, addr))
// @ ensures  asize(g.base) == old(asize(g.base)) - ite(removed, 1, 0)
func (g *Group) Remove(addr address) (removed bool) {
	return g.base.Remove(addr)
}

// Has reports whether addr is in the base set. It does NOT consult roles;
// use HasAny for an aggregated check.
// @ requires reads(g.base) && reads(ASet(g.base))
// @ ensures  reads(g.base) && reads(ASet(g.base)) && unchanged(g.base)
// @ ensures  result == amember(g.base, addr)
func (g *Group) Has(addr address) bool {
	return g.base.Has(addr)
}

// Size returns the number of addresses in the base set only.
// @ requires reads(g.base) && reads(ASet(g.base))
// @ ensures  reads(g.base) && reads(ASet(g.base)) && unchanged(g.base)
// @ ensures  result == asize(g.base)
func (g *Group) Size() int {
	return g.base.Size()
}


// --- Role registry ---

// AddRole registers a new empty role. Returns ErrEmptyName if name is
// empty, ErrRoleExists if a role of that name already exists.
// @ requires reads(g.roles) && owns(BTree(g.roles))
// @ ensures  reads(g.roles) && owns(BTree(g.roles))
// @ ensures  result2 == nil ==> bstored(g.roles, name) == result && !old(bstored(g.roles, name) != nil)
func (g *Group) AddRole(name string) (*Role, error) {
	if name == "" {
		return nil, ErrEmptyName
	}
	if g.roles.Has(name) {
		return nil, ErrRoleExists
	}
	r := newRole(name)
	g.roles.Set(name, r)
	return r, nil
}

// GetRole returns the mutable role if it exists.
//
// SECURITY: the returned *Role exposes mutators (Members().Add/Remove,
// SetMeta). Do not pass it to untrusted callers — use GetRole on a
// *ReadonlyGroup for cross-realm exposure.
// @ requires reads(g.roles) && reads(BTree(g.roles))
// @ ensures  reads(g.roles) && reads(BTree(g.roles))
func (g *Group) GetRole(name string) (r *Role, found bool) {
	r, found = g.roles.Get(name).(*Role)
	return r, found
}

// HasRole reports whether a role with the given name exists.
// @ requires reads(g.roles) && reads(BTree(g.roles))
// @ ensures  reads(g.roles) && reads(BTree(g.roles))
// @ ensures  result == (bstored(g.roles, name) != nil)
func (g *Group) HasRole(name string) bool {
	return g.roles.Has(name)
}

// RemoveRole removes the named role and its membership records. Members of
// the removed role are NOT removed from the base set or from any other
// role; only this role's own data is discarded. Returns false if no such
// role exists.
// @ requires reads(g.roles) && owns(BTree(g.roles))
// @ ensures  reads(g.roles) && owns(BTree(g.roles))
// @ ensures  bstored(g.roles, name) == nil && removed == (old(bstored(g.roles, name)) != nil)
func (g *Group) RemoveRole(name string) (removed bool) {
	_, removed = g.roles.Remove(name)
	return removed
}

// RoleCount returns the number of registered roles.
// @ requires reads(g.roles) && reads(BTree(g.roles))
// @ ensures  reads(g.roles) && reads(BTree(g.roles))
func (g *Group) RoleCount() int {
	return g.roles.Size()
}


// --- Aggregations across base + all roles ---










// Role is a named bucket of addresses with optional metadata.
//
// A Role is always owned by a parent Group; the only way to obtain a *Role
// is Group.AddRole or Group.GetRole. See the Group doc for the realm-
// boundary rules that govern passing *Role values around.
type Role struct {
	name    string
	members *addrset.Set
	meta    any
}

// newRole constructs a new empty role with the given name. Unexported: the
// only valid path to a *Role is via Group.AddRole, which registers it in
// the parent Group's role registry. A detached Role has no useful API.
// @ ensures owns(result.name) && owns(result.members) && owns(result.meta) && result.name == name
func newRole(name string) *Role {
	return &Role{
		name:    name,
		members: &addrset.Set{},
	}
}

// Name returns the role's registry name.
// @ requires reads(r.name)
// @ ensures  reads(r.name) && result == r.name
func (r *Role) Name() string {
	return r.name
}

// Members returns a mutable reference to the role's member set; mutations
// through the returned pointer affect the role.
//
// SECURITY: the returned *addrset.Set is mutable. Do not expose it to
// untrusted callers — use Role.Readonly().Members() for a
// cross-realm-safe view.
// @ requires reads(r.members)
// @ ensures  reads(r.members) && result == r.members
func (r *Role) Members() *addrset.Set {
	return r.members
}

// Meta returns the role's metadata slot. See the package doc for the rule
// against storing mutable pointers in meta.
// @ requires reads(r.meta)
// @ ensures  reads(r.meta) && result == r.meta
func (r *Role) Meta() any {
	return r.meta
}

// SetMeta sets the role's metadata slot. Passing nil clears it.
//
// SECURITY: do NOT store a pointer whose type has a mutator method (this
// includes common /p/ types like *addrset.Set or *avl.Tree) if untrusted
// realms may hold a Readonly() view of this Group. Meta() returns the stored
// value as-is, so a foreign reader can invoke that method and borrow rule #2
// commits the write under this (the allocating) realm's authority. A direct
// field write through the pointer is still blocked by the realm-ownership
// gate — the leak is specifically mutator-method dispatch. Prefer value types
// with no internal pointers. See the package doc.
// @ requires owns(r.meta)
// @ ensures  owns(r.meta) && r.meta == meta
func (r *Role) SetMeta(meta any) {
	r.meta = meta
}

// Readonly returns a read-only view of the group.
// @ ensures owns(result.group) && result.group == g
func (g *Group) Readonly() *ReadonlyGroup {
	return &ReadonlyGroup{group: g}
}

// Readonly returns a read-only view of the role.
// @ ensures owns(result.role) && result.role == r
func (r *Role) Readonly() *ReadonlyRole {
	return &ReadonlyRole{role: r}
}

type ReadonlyRole struct {
	role *Role
}

// @ requires reads(rr.role.name)
// @ ensures  reads(rr.role.name) && result == rr.role.name
func (rr ReadonlyRole) Name() string {
	return rr.role.name
}

// @ requires reads(rr.role.members)
// @ ensures  reads(rr.role.members)
func (rr ReadonlyRole) Members() *addrset.ReadonlySet {
	return rr.role.members.Readonly()
}

// @ requires reads(rr.role.meta)
// @ ensures  reads(rr.role.meta) && result == rr.role.meta
func (rr ReadonlyRole) Meta() any {
	return rr.role.meta
}

type ReadonlyGroup struct {
	group *Group
}

// A view hands out reads only: a read share in, the same share out, and
// nothing written in between, so it cannot add a member twice or at all.
// @ requires reads(rg.group.base) && reads(ASet(rg.group.base))
// @ ensures  reads(rg.group.base) && reads(ASet(rg.group.base)) && result == amember(rg.group.base, addr)
func (rg ReadonlyGroup) Has(addr address) bool {
	return rg.group.Has(addr)
}

// @ requires reads(rg.group.base) && reads(ASet(rg.group.base))
// @ ensures  reads(rg.group.base) && reads(ASet(rg.group.base)) && result == asize(rg.group.base)
func (rg ReadonlyGroup) Size() int {
	return rg.group.Size()
}

// @ requires reads(rg.group.roles) && reads(BTree(rg.group.roles))
// @ ensures  reads(rg.group.roles) && reads(BTree(rg.group.roles))
func (rg ReadonlyGroup) GetRole(name string) (rr *ReadonlyRole, found bool) {
	r, ok := rg.group.GetRole(name)
	if !ok {
		return nil, false
	}
	return r.Readonly(), true
}

// @ requires reads(rg.group.roles) && reads(BTree(rg.group.roles))
// @ ensures  reads(rg.group.roles) && reads(BTree(rg.group.roles)) && result == (bstored(rg.group.roles, name) != nil)
func (rg ReadonlyGroup) HasRole(name string) bool {
	return rg.group.HasRole(name)
}

// @ requires reads(rg.group.roles) && reads(BTree(rg.group.roles))
// @ ensures  reads(rg.group.roles) && reads(BTree(rg.group.roles))
func (rg ReadonlyGroup) RoleCount() int {
	return rg.group.RoleCount()
}
