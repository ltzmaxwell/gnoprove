package accesscontrol

// @ use "ownable/owner"

import (
	"chain"
	"errors"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/ownable/v0"
)

// Verbatim from gno.land/p/nt/accesscontrol/v0 (accesscontrol.gno,
// errors.gno) but for `// @` lines. Proved: a role's admin changes only by
// that admin; only the container's owner creates a role, and a new role's
// admin is that owner. Left out: GrantRole, RevokeRole, RenounceRole.

const (
	RoleCreatedEvent   = "RoleCreated"
	RoleGrantedEvent   = "RoleGranted"
	RoleRevokedEvent   = "RoleRevoked"
	RoleRenouncedEvent = "RoleRenounced"
	RoleSetEvent       = "RoleSet"
)

var (
	ErrNotMatchAccount = errors.New("accesscontrol: caller confirmation does not match account")
	ErrRoleSameName    = errors.New("accesscontrol: role already exists with the same name")
	ErrRoleNotFound    = errors.New("accesscontrol: role not found")
	ErrAccountNotRole  = errors.New("accesscontrol: this account does not have the role")
	ErrNameRole        = errors.New("accesscontrol: role name cannot be empty or exceed 30 characters")
	ErrNotOwner        = errors.New("accesscontrol: caller is not the owner of the role")
)

// Role struct to store role information
type Role struct {
	Name    string
	Holders *avl.Tree // address -> struct{}
	Ownable *ownable.Ownable
}

// Roles struct to store all Roles information
type Roles struct {
	Roles       []*Role
	UserToRoles avl.Tree // address -> []*Role
	Ownable     *ownable.Ownable
}

// @ ensures (result == nil) == (len(name) <= 30 && name != "")
func validRoleName(name string) error {
	if len(name) > 30 || name == "" {
		return ErrNameRole
	}
	return nil
}

// NewRole creates a new instance of Role
// @ ensures (result2 == nil) == (len(name) <= 30 && name != "")
// @ ensures result2 == nil ==> result != nil && owns(result.Name) && owns(result.Holders) && owns(result.Ownable)
// @ ensures result2 == nil ==> result.Name == name && owns(Owned(result.Ownable)) && ownerOf(result.Ownable) == admin
func NewRole(name string, admin address) (*Role, error) {
	if err := validRoleName(name); err != nil {
		return nil, ErrNameRole
	}

	return &Role{
		Name:    name,
		Holders: avl.NewTree(),
		Ownable: ownable.NewWithAddress(admin),
	}, nil
}

// CreateRole create a new role within the realm. rlm must be the
// caller's own captured cur; rlm.Previous().Address() must equal the
// owner of the Roles container.
// Only the container's owner creates a role, and the new role's admin is it.
// @ requires reads(rs.Ownable) && reads(Owned(rs.Ownable))
// @ requires ownsAll(rs.Roles) && len(rs.Roles) <= cap(rs.Roles)
// @ requires for each i, x in rs.Roles: for each j, y in rs.Roles where i < j: x != y
// @ requires for each k, x in rs.Roles: x != nil && reads(x.Name)
// @ ensures  reads(rs.Ownable) && reads(Owned(rs.Ownable)) && ownsAll(rs.Roles)
// @ ensures  result2 == nil ==> rs.Ownable != nil && callerOf(rlm) == ownerOf(rs.Ownable) && result != nil
// @ ensures  result2 == nil ==> reads(result.Ownable) && owns(Owned(result.Ownable)) && ownerOf(result.Ownable) == ownerOf(rs.Ownable)
func (rs *Roles) CreateRole(_ int, rlm realm, name string) (*Role, error) {
	if err := validRoleName(name); err != nil {
		return nil, ErrNameRole
	}

	if !rlm.IsCurrent() {
		return nil, ErrNotOwner
	}
	if !rs.Ownable.OwnedBy(rlm.Previous().Address()) {
		return nil, ErrNotOwner
	}

	// @ invariant reads(rs.Ownable) && reads(Owned(rs.Ownable)) && rs.Ownable != nil && callerOf(rlm) == ownerOf(rs.Ownable)
	// @ invariant ownsAll(rs.Roles) && len(rs.Roles) <= cap(rs.Roles) && rs.Roles == old(rs.Roles) && len(rs.Roles) == old(len(rs.Roles))
	// @ invariant for each i, x in rs.Roles: for each j, y in rs.Roles where i < j: x != y
	// @ invariant for each k, x in rs.Roles: x != nil && reads(x.Name)
	for _, role := range rs.Roles {
		// @ assert role == view(rs.Roles)[i_range]
		if role.Name == name {
			return nil, ErrRoleSameName
		}
	}

	role, err := NewRole(name, rs.Ownable.Owner())
	if err != nil {
		return nil, err
	}

	rs.Roles = append(rs.Roles, role)

	chain.Emit(
		RoleCreatedEvent,
		"roleName", name,
		"sender", rs.Ownable.Owner().String(),
	)

	return role, nil
}

// Only the role's admin moves the admin.
// @ requires reads(r.Name) && reads(r.Ownable) && owns(Owned(r.Ownable))
// @ ensures  reads(r.Name) && reads(r.Ownable) && owns(Owned(r.Ownable))
// @ ensures  callerOf(rlm) != old(ownerOf(r.Ownable)) ==> result != nil
// @ ensures  result != nil ==> ownerOf(r.Ownable) == old(ownerOf(r.Ownable))
// @ ensures  result == nil ==> ownerOf(r.Ownable) == admin
func (r *Role) SetRoleAdmin(_ int, rlm realm, admin address) error {
	if err := r.Ownable.TransferOwnership(0, rlm, admin); err != nil {
		return err
	}

	chain.Emit(
		RoleSetEvent,
		"roleName", r.Name,
		"newAdminRole", r.Ownable.Owner().String(),
	)

	return nil
}

// HasAccount check if an account has a specific role
// @ requires reads(r.Holders, wildcard) && reads(Tree(r.Holders), 1/4)
// @ ensures  reads(r.Holders, wildcard) && reads(Tree(r.Holders), 1/4)
func (r *Role) HasAccount(account address) bool {
	return r.Holders.Has(account.String())
}

// FindRole searches for a role by its name
// @ requires ownsAll(rs.Roles) && len(rs.Roles) <= cap(rs.Roles)
// @ requires for each i, x in rs.Roles: for each j, y in rs.Roles where i < j: x != y
// @ requires for each k, x in rs.Roles: x != nil && reads(x.Name) && reads(x.Holders)
// @ requires for each i, x in rs.Roles: for each j, y in rs.Roles where i < j: x.Holders != y.Holders
// @ requires for each k, x in rs.Roles: owns(Tree(x.Holders))
// @ ensures  result2 == nil ==> result != nil && reads(result.Name, wildcard) && result.Name == name
// @ ensures  result2 == nil ==> reads(result.Holders, wildcard) && owns(Tree(result.Holders))
// @ ensures  ownsAll(rs.Roles) && rs.Roles == old(rs.Roles)
func (rs *Roles) FindRole(name string) (*Role, error) {
	// @ invariant ownsAll(rs.Roles) && len(rs.Roles) <= cap(rs.Roles) && rs.Roles == old(rs.Roles) && len(rs.Roles) == old(len(rs.Roles))
	// @ invariant for each i, x in rs.Roles: for each j, y in rs.Roles where i < j: x != y
	// @ invariant for each k, x in rs.Roles: x != nil && reads(x.Name) && x == old(x) && x.Name == old(x.Name) && reads(x.Holders)
	// @ invariant for each i, x in rs.Roles: for each j, y in rs.Roles where i < j: x.Holders != y.Holders
	// @ invariant for each k, x in rs.Roles: owns(Tree(x.Holders))
	for _, role := range rs.Roles {
		// @ assert role == view(rs.Roles)[i_range]
		if role.Name == name {
			return role, nil
		}
	}

	return nil, ErrRoleNotFound
}

// RenounceRole allows an account to renounce a role it holds. rlm must
// be the caller's own captured cur; the renouncer is
// rlm.Previous().Address(). Closing the forgery here matters: without
// it, any external realm could force a victim to renounce a role by
// passing the victim's address as caller.
// @ requires ownsAll(rs.Roles) && len(rs.Roles) <= cap(rs.Roles)
// @ requires for each i, x in rs.Roles: for each j, y in rs.Roles where i < j: x != y
// @ requires for each k, x in rs.Roles: x != nil && reads(x.Name) && reads(x.Holders)
// @ requires for each i, x in rs.Roles: for each j, y in rs.Roles where i < j: x.Holders != y.Holders
// @ requires for each k, x in rs.Roles: owns(Tree(x.Holders))
func (rs *Roles) RenounceRole(_ int, rlm realm, name string) error {
	r, err := rs.FindRole(name)
	if err != nil {
		return ErrRoleNotFound
	}

	if !rlm.IsCurrent() {
		return ErrAccountNotRole
	}
	caller := rlm.Previous().Address()
	if !r.HasAccount(caller) {
		return ErrAccountNotRole
	}

	r.Holders.Remove(caller.String())

	chain.Emit(
		RoleRenouncedEvent,
		"roleName", r.Name,
		"account", caller.String(),
		"sender", caller.String(),
	)

	return nil
}
