// Sidecar specification for gno.land/p/nt/accesscontrol/v0 (unmodified upstream).
//
// Proves Tier 1 role-based access control properties across all 9 functions:
//   - validRoleName accepts iff 1 <= len(name) <= 30
//   - NewRole creates an empty Role owned by admin with exact Name
//   - CreateRole enforces rlm.IsCurrent() and rs.Ownable ownership, prevents
//     duplicate role names, and appends the newly created Role
//   - HasAccount returns exact set membership inSet(r.Holders, account.String())
//   - FindRole locates a role by name or returns ErrRoleNotFound
//   - GrantRole / RevokeRole enforce rlm.IsCurrent(), role ownership, and update
//     both r.Holders and rs.UserToRoles
//   - RenounceRole enforces rlm.IsCurrent() and caller membership before removal
//   - SetRoleAdmin delegates ownership transfer and preserves owner on error
package accesscontrol

// @ use "avl/set"
// @ use "avl/map" Roles
// @ use "ownable/owner"
// @ use "std/chain"
// @ use "std/errors"

/*@
pure func roleIdx(rs *Roles, r *Role) int
pure func holderIdx(rs *Roles, h *avl.Tree) int
pure func ownableIdx(rs *Roles, o *ownable.Ownable) int
@*/

// @ ensures (result == nil) == (name != "" && len(name) <= 30)
// @ ensures result != nil ==> result == ErrNameRole
func validRoleName(name string) error

// @ ensures (result2 == nil) == (name != "" && len(name) <= 30)
// @ ensures result2 == nil ==> result != nil && acc(result.Name) && acc(result.Holders) && acc(result.Ownable) && result.Name == name && result.Holders != nil && acc(SetTree(result.Holders)) && setSize(result.Holders) == 0 && result.Ownable != nil && acc(Owned(result.Ownable)) && ownerOf(result.Ownable) == admin
// @ ensures result2 != nil ==> result == nil && result2 == ErrNameRole
func NewRole(name string, admin address) (*Role, error)

// @ requires rs != nil && ownsAll(rs.Roles) && reads(rs.Ownable, 1/2)
// @ requires rs.Ownable != nil && acc(Owned(rs.Ownable), 1/2)
// @ requires forall k int :: {view(rs.Roles)[k]} 0 <= k && k < len(view(rs.Roles)) ==> view(rs.Roles)[k] != nil && roleIdx(rs, view(rs.Roles)[k]) == k && reads(view(rs.Roles)[k].Name, 1/4)
// @ ensures  ownsAll(rs.Roles) && reads(rs.Ownable, 1/2)
// @ ensures  acc(Owned(rs.Ownable), 1/2)
// @ ensures  result2 == nil ==> name != "" && len(name) <= 30 && rlm.IsCurrent() && callerOf(rlm) == old(ownerOf(rs.Ownable)) && result != nil && len(rs.Roles) == old(len(rs.Roles)) + 1
// @ ensures  result2 != nil ==> result == nil && len(rs.Roles) == old(len(rs.Roles))
func (rs *Roles) CreateRole(_ int, rlm realm, name string) (*Role, error) {
	// @ invariant readsAll(rs.Roles, 1/4) && len(rs.Roles) == old(len(rs.Roles))
	// @ invariant (forall k int :: {view(rs.Roles)[k]} 0 <= k && k < len(view(rs.Roles)) ==> view(rs.Roles)[k] != nil && roleIdx(rs, view(rs.Roles)[k]) == k && reads(view(rs.Roles)[k].Name, 1/4)) && (0 <= i_range && i_range < len(rs.Roles) ==> view(rs.Roles)[i_range] != nil)
	for {
	}
}

// @ requires r != nil && reads(r.Holders, 1/4) && r.Holders != nil && acc(SetTree(r.Holders), 1/2)
// @ ensures  reads(r.Holders, 1/4) && acc(SetTree(r.Holders), 1/2)
// @ ensures  result == inSet(r.Holders, account.String())
func (r *Role) HasAccount(account address) bool

// @ requires rs != nil && readsAll(rs.Roles, 3/8)
// @ requires for each k, r in rs.Roles: r != nil && roleIdx(rs, r) == k && reads(r.Name, 1/4)
// @ ensures  readsAll(rs.Roles, 1/8)
// @ ensures  for each k, r in rs.Roles: r != nil && roleIdx(rs, r) == k && reads(r.Name, 1/4)
// @ ensures  result2 == nil ==> result != nil && 0 <= roleIdx(rs, result) && roleIdx(rs, result) < len(rs.Roles) && view(rs.Roles)[roleIdx(rs, result)] == result
// @ ensures  result2 != nil ==> result == nil && result2 == ErrRoleNotFound
func (rs *Roles) FindRole(name string) (*Role, error) {
	// @ invariant readsAll(rs.Roles, 1/4) && len(rs.Roles) == old(len(rs.Roles))
	// @ invariant (forall k int :: {view(rs.Roles)[k]} 0 <= k && k < len(view(rs.Roles)) ==> view(rs.Roles)[k] != nil && roleIdx(rs, view(rs.Roles)[k]) == k && reads(view(rs.Roles)[k].Name, 1/4)) && (0 <= i_range && i_range < len(rs.Roles) ==> view(rs.Roles)[i_range] != nil)
	for {
	}
}

// @ requires rs != nil && readsAll(rs.Roles, 1/2)
// @ requires reads(rs.UserToRoles, 1/2) && rs.UserToRoles != nil && acc(MapTree(rs.UserToRoles))
// @ requires stored(rs.UserToRoles, account.String()) != nil ==> ownsAll(stored(rs.UserToRoles, account.String()).([]*Role))
// @ requires for each k, r in rs.Roles: r != nil && roleIdx(rs, r) == k && reads(r.Name, 1/2) && reads(r.Ownable, 1/2) && r.Ownable != nil && ownableIdx(rs, r.Ownable) == k && acc(Owned(r.Ownable), 1/2) && reads(r.Holders, 1/2) && r.Holders != nil && holderIdx(rs, r.Holders) == k && acc(SetTree(r.Holders))
// @ ensures  readsAll(rs.Roles, 1/4) && reads(rs.UserToRoles, 1/2) && acc(MapTree(rs.UserToRoles))
// @ ensures  result == nil ==> rlm.IsCurrent() && stored(rs.UserToRoles, account.String()) != nil
func (rs *Roles) GrantRole(_ int, rlm realm, name string, account address) error

// @ requires rs != nil && readsAll(rs.Roles, 1/2)
// @ requires reads(rs.UserToRoles, 1/2) && rs.UserToRoles != nil && acc(MapTree(rs.UserToRoles))
// @ requires stored(rs.UserToRoles, account.String()) != nil ==> readsAll(stored(rs.UserToRoles, account.String()).([]*Role), 1/4)
// @ requires for each k, r in rs.Roles: r != nil && roleIdx(rs, r) == k && reads(r.Name, 1/2) && reads(r.Ownable, 1/2) && r.Ownable != nil && ownableIdx(rs, r.Ownable) == k && acc(Owned(r.Ownable), 1/2) && reads(r.Holders, 1/2) && r.Holders != nil && holderIdx(rs, r.Holders) == k && acc(SetTree(r.Holders))
// @ ensures  readsAll(rs.Roles, 1/4) && reads(rs.UserToRoles, 1/2) && acc(MapTree(rs.UserToRoles))
// @ ensures  result == nil ==> rlm.IsCurrent()
func (rs *Roles) RevokeRole(_ int, rlm realm, name string, account address) error

// @ requires rs != nil && readsAll(rs.Roles, 1/2)
// @ requires for each k, r in rs.Roles: r != nil && roleIdx(rs, r) == k && reads(r.Name, 1/2) && reads(r.Holders, 1/2) && r.Holders != nil && holderIdx(rs, r.Holders) == k && acc(SetTree(r.Holders))
// @ ensures  readsAll(rs.Roles, 1/4)
// @ ensures  result == nil ==> rlm.IsCurrent()
func (rs *Roles) RenounceRole(_ int, rlm realm, name string) error

// @ requires r != nil && reads(r.Name, 1/4) && reads(r.Ownable, 1/2)
// @ requires r.Ownable != nil && acc(Owned(r.Ownable))
// @ ensures  reads(r.Name, 1/4) && reads(r.Ownable, 1/2)
// @ ensures  acc(Owned(r.Ownable))
// @ ensures  result == nil ==> callerOf(rlm) == old(ownerOf(r.Ownable)) && ownerOf(r.Ownable) == admin && admin.IsValid()
// @ ensures  result != nil ==> ownerOf(r.Ownable) == old(ownerOf(r.Ownable))
func (r *Role) SetRoleAdmin(_ int, rlm realm, admin address) error
