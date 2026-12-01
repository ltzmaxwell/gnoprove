package users

// Verbatim from gno.land/r/sys/users (store.gno, users.gno, api.gno,
// canonical.gno, errors.gno, admin.gno) but for `// @` lines. Proved, as a
// realm invariant: every name nameStore holds is the record addressStore holds
// under exactly one address; the address maps back to its current name; every
// write keeps every name (a rename adds an alias) and every record's address;
// after genesis only a controller writes. Left out: render.gno; the read-only
// views GetReadonlyAddrStore, GetReadOnlyNameStore and makeUserDataSafe (the
// trees handed to rotree with a callback it calls); Controllers (a closure
// appending to a slice it captures).
// @ use "std/realm"
// @ use "std/address"
// @ use "bptree/map"
// @ use "addrset/set"
// @ use "std/calls"
// @ invariant owns(BTree(nameStore)) && owns(BTree(addressStore)) && owns(BTree(canonicalStore)) && owns(ASet(controllers))
// @ invariant owns(nameStore.fanout) && owns(addressStore.fanout) && owns(canonicalStore.fanout)
// @ invariant for each a, x in addressStore where x != nil: bkeyOf(addressStore, x) == a
// @ invariant for each a, x in addressStore where x != nil: owns(x.(*UserData).addr) && owns(x.(*UserData).username) && owns(x.(*UserData).deleted)
// @ invariant for each a, x in addressStore where x != nil: string(x.(*UserData).addr) == a
// @ invariant for each a, x in addressStore where x != nil: bstored(nameStore, x.(*UserData).username) == x
// @ invariant for each cn, x in canonicalStore where x != nil: bstored(nameStore, x.(string)) != nil
// @ invariant for each n, x in nameStore where x != nil: bstored(addressStore, bkeyOf(addressStore, x)) == x

import (
	"chain"
	"chain/runtime"
	"regexp"
	"gno.land/p/nt/bptree/v0"
	"gno.land/p/nt/ufmt/v0"
	"strings"
	"errors"
	"gno.land/p/moul/addrset/v0"
	"gno.land/r/gov/dao"
)



var (
	nameStore    = bptree.NewBPTree32() // name/aliases > *UserData
	addressStore = bptree.NewBPTree32() // address > *UserData

	reAddressLookalike = regexp.MustCompile(`^g1[a-z0-9]{20,38}$`)

	// reName mirrors gno's package-name shape (gnovm/pkg/gnolang/mempackage.go
	// `Re_name`): start with a lowercase letter, optional alphanumeric body,
	// then any number of (separator + alphanumeric run) — so single hyphens
	// or underscores are allowed BETWEEN alphanumerics, but consecutive
	// separators (`--`, `__`, `-_`, `_-`) are rejected, and so are leading
	// or trailing separators. Lowercase-only — closes the case-confusable
	// squatting concern (Alice vs alice were two distinct names under the
	// previous case-preserving regex). Length cap of 64 enforced separately
	// in validateName.
	reName = regexp.MustCompile(`^[a-z][a-z0-9]*([_-][a-z0-9]+)*$`)
)

const maxNameLen = 64

const (
	RegisterUserEvent = "Registered"
	UpdateNameEvent   = "Updated"
	DeleteUserEvent   = "Deleted"
)

type UserData struct {
	addr     address
	username string // contains the latest name of a user
	deleted  bool
}

func (u UserData) Name() string {
	return u.username
}

func (u UserData) Addr() address {
	return u.addr
}

// IsDeleted reports whether this user record is missing or marked deleted.
// A nil receiver returns true — "the user does not exist" is semantically
// indistinguishable from "the user was deleted" for callers that need to
// gate further state changes. This lets call sites collapse the nil check
// and the deleted check into a single guard:
//
//	if u.IsDeleted() {
//	    return ErrUserNotExistOrDeleted
//	}
// @ requires u != nil && bstored(addressStore, bkeyOf(addressStore, u)) != u ==> reads(u.deleted)
// @ ensures  u != nil && bstored(addressStore, bkeyOf(addressStore, u)) != u ==> reads(u.deleted)
// @ ensures  result == (u == nil || u.deleted)
// @ ensures  for each k, x in nameStore: x == old(x)
// @ ensures  for each k, x in addressStore: x == old(x)
// @ ensures  forall v any :: {bkeyOf(addressStore, v)} bkeyOf(addressStore, v) == old(bkeyOf(addressStore, v))
// @ ensures  forall b address :: {amember(controllers, b)} amember(controllers, b) == old(amember(controllers, b))
func (u *UserData) IsDeleted() bool {
	if u == nil {
		return true
	}
	return u.deleted
}

// RenderLink provides a render link to the user page on gnoweb
// `linkText` is optional
func (u UserData) RenderLink(linkText string) string {
	if linkText == "" {
		return ufmt.Sprintf("[@%s](/u/%s)", u.username, u.username)
	}

	return ufmt.Sprintf("[%s](/u/%s)", linkText, u.username)
}

// registerUser adds a new user to the system without checking controllers.
// The ignoreCanonical flag suppresses ErrCanonicalCollision; the canonical
// store is written either way (decision #14: later-wins on bypass).
// @ ensures result == nil ==> bstored(nameStore, name) == bstored(addressStore, address_XXX.String()) && bstored(addressStore, address_XXX.String()) != nil
// @ ensures for each n, x in nameStore where old(x) != nil: x == old(x)
// @ ensures for each a, x in addressStore where old(x) != nil: x == old(x)
func registerUser(cur realm, name string, address_XXX address, ignoreCanonical bool) error {
	// Validate name
	if err := validateName(name); err != nil {
		return err
	}

	// Validate address
	if !address_XXX.IsValid() {
		return ErrInvalidAddress
	}

	// Check if name is taken (exact-string match precedes canonical check)
	if nameStore.Has(name) {
		return ErrNameTaken
	}

	canonical := Canonicalize(name)
	if !ignoreCanonical {
		if canonicalStore.Has(canonical) {
			return ErrCanonicalCollision
		}
	}

	raw := addressStore.Get(address_XXX.String())
	if raw != nil {
		// Cannot re-register after deletion
		if raw.(*UserData).IsDeleted() {
			return ErrDeletedUser
		}

		// For a second name, use UpdateName
		return ErrAlreadyHasName
	}

	// Create UserData
	data := &UserData{
		addr:     address_XXX,
		username: name,
		deleted:  false,
	}

	// Set corresponding stores
	nameStore.Set(name, data)
	addressStore.Set(address_XXX.String(), data)
	canonicalStore.Set(canonical, name)

	chain.Emit(RegisterUserEvent,
		"name", name,
		"address", address_XXX.String(),
	)
	return nil
}

// RegisterUser adds a new user to the system. Enforces canonical-
// collision detection: a name whose Canonicalize-form matches a prior
// registration returns ErrCanonicalCollision.
// @ ensures result == nil ==> runtime.ChainHeight() == 0 || old(amember(controllers, callerOf(cur)))
// @ ensures for each n, x in nameStore where old(x) != nil: x == old(x)
// @ ensures for each a, x in addressStore where old(x) != nil: x == old(x)
func RegisterUser(cur realm, name string, address_XXX address) error {
	// IsCurrent before Previous, as UpdateName/Delete below already do. The
	// file was inconsistent: those three checked it, these two did not.
	if !cur.IsCurrent() {
		return NewErrNotWhitelisted(0, cur.Previous())
	}
	// At genesis (height 0), allow any caller to register users.
	// After genesis, only whitelisted controllers can register.
	if runtime.ChainHeight() > 0 && !controllers.Has(cur.Previous().Address()) {
		return NewErrNotWhitelisted(0, cur.Previous())
	}

	return registerUser(cur, name, address_XXX, false)
}

// RegisterUserIgnoreCanonical is the bypass path: same controller-
// whitelist gate, but ErrCanonicalCollision is suppressed. The canonical
// store is still written; a prior entry with the same canonical key is
// silently overwritten (decision #14, later-wins). Use sparingly — names
// registered here can canonical-collide with existing ones, weakening
// confusable protection for everyone.
// @ ensures result == nil ==> runtime.ChainHeight() == 0 || old(amember(controllers, callerOf(cur)))
// @ ensures for each n, x in nameStore where old(x) != nil: x == old(x)
// @ ensures for each a, x in addressStore where old(x) != nil: x == old(x)
func RegisterUserIgnoreCanonical(cur realm, name string, address_XXX address) error {
	// IsCurrent before Previous, as UpdateName/Delete below already do. The
	// file was inconsistent: those three checked it, these two did not.
	if !cur.IsCurrent() {
		return NewErrNotWhitelisted(0, cur.Previous())
	}
	if runtime.ChainHeight() > 0 && !controllers.Has(cur.Previous().Address()) {
		return NewErrNotWhitelisted(0, cur.Previous())
	}

	return registerUser(cur, name, address_XXX, true)
}

// updateName adds a name that is associated with a specific address without
// checking controllers. The ignoreCanonical flag suppresses
// ErrCanonicalCollision; the canonical store is written either way (decision
// #14: later-wins on bypass).
//
// All previous names are preserved and resolvable.
// The new name is the default value returned for address lookups.
// @ requires u != nil ==> bstored(addressStore, bkeyOf(addressStore, u)) == u
// @ requires u != nil && bstored(addressStore, bkeyOf(addressStore, u)) != u ==> owns(u.username) && owns(u.deleted)
// @ ensures for each n, x in nameStore where old(x) != nil: x == old(x)
// @ ensures for each a, x in addressStore where old(x) != nil: x == old(x)
// @ ensures result == nil ==> u != nil && bstored(addressStore, bkeyOf(addressStore, u)) == u && bstored(nameStore, newName) == u && u.username == newName
func (u *UserData) updateName(newName string, ignoreCanonical bool) error {
	// IsDeleted handles both branches: nil receiver (user never existed)
	// AND a non-nil receiver whose .deleted is true (a controller cached
	// the *UserData pointer before the user was deleted by a separate
	// controller or governance proposal). Without the deleted-flag branch,
	// nameStore.Set(newName, u) would insert an alias pointing at a
	// deleted user — Has(newName) returns true forever but Resolve(newName)
	// returns nil (Resolve* APIs filter deleted), so the name is squatted
	// with no recovery path. (audit finding #3)
	if u.IsDeleted() {
		return ErrUserNotExistOrDeleted
	}

	// Validate name
	if err := validateName(newName); err != nil {
		return err
	}

	// Check if the requested Alias is already taken (exact-string match)
	if nameStore.Has(newName) {
		return ErrNameTaken
	}

	canonical := Canonicalize(newName)
	if !ignoreCanonical {
		// No self-collision filter (decision #15): even the user's OWN
		// prior canonical claim blocks the rename. Prevents accumulating
		// confusable aliases of one's own name through free renames. The
		// only path to a self-confusable rename is DAO governance via
		// ProposeUpdateName.
		if canonicalStore.Has(canonical) {
			return ErrCanonicalCollision
		}
	}

	// @ assert bstored(addressStore, bkeyOf(addressStore, u)) == u
	u.username = newName
	nameStore.Set(newName, u)
	canonicalStore.Set(canonical, newName)

	chain.Emit(UpdateNameEvent,
		"alias", newName,
		"address", u.addr.String(),
	)
	return nil
}

// UpdateName adds a name that is associated with a specific address.
// Enforces canonical-collision detection.
// All previous names are preserved and resolvable.
// The new name is the default value returned for address lookups.
//
// rlm is the cur of the caller's enclosing crossing function (passed as
// data via the `_ int, rlm realm` non-crossing form). rlm.Address() is
// the calling realm against which we authorize.
// @ requires u != nil ==> bstored(addressStore, bkeyOf(addressStore, u)) == u
// @ requires u != nil && bstored(addressStore, bkeyOf(addressStore, u)) != u ==> owns(u.username) && owns(u.deleted)
// @ ensures result == nil ==> old(amember(controllers, rlm.Address()))
// @ ensures for each n, x in nameStore where old(x) != nil: x == old(x)
// @ ensures for each a, x in addressStore where old(x) != nil: x == old(x)
func (u *UserData) UpdateName(_ int, rlm realm, newName string) error {
	if !rlm.IsCurrent() {
		return ErrInvalidRealm
	}
	if u.IsDeleted() {
		return ErrUserNotExistOrDeleted
	}

	// Validate caller
	if !controllers.Has(rlm.Address()) {
		return NewErrNotWhitelisted(0, rlm)
	}

	return u.updateName(newName, false)
}

// UpdateNameIgnoreCanonical is the bypass path: same controller-
// whitelist gate, but ErrCanonicalCollision is suppressed. The canonical
// store is still written; a prior entry with the same canonical key is
// silently overwritten (decision #14, later-wins).
// @ requires u != nil ==> bstored(addressStore, bkeyOf(addressStore, u)) == u
// @ requires u != nil && bstored(addressStore, bkeyOf(addressStore, u)) != u ==> owns(u.username) && owns(u.deleted)
// @ ensures result == nil ==> old(amember(controllers, rlm.Address()))
// @ ensures for each n, x in nameStore where old(x) != nil: x == old(x)
// @ ensures for each a, x in addressStore where old(x) != nil: x == old(x)
func (u *UserData) UpdateNameIgnoreCanonical(_ int, rlm realm, newName string) error {
	if !rlm.IsCurrent() {
		return ErrInvalidRealm
	}
	if u.IsDeleted() {
		return ErrUserNotExistOrDeleted
	}

	if !controllers.Has(rlm.Address()) {
		return NewErrNotWhitelisted(0, rlm)
	}

	return u.updateName(newName, true)
}

// delete marks a user and all their aliases as deleted without checking controllers.
// @ requires u != nil ==> bstored(addressStore, bkeyOf(addressStore, u)) == u
// @ requires u != nil && bstored(addressStore, bkeyOf(addressStore, u)) != u ==> owns(u.username) && owns(u.deleted)
// @ ensures for each n, x in nameStore where old(x) != nil: x == old(x)
// @ ensures for each a, x in addressStore where old(x) != nil: x == old(x)
func (u *UserData) delete() error {
	if u.IsDeleted() {
		return ErrUserNotExistOrDeleted
	}

	u.deleted = true

	chain.Emit(DeleteUserEvent, "address", u.addr.String())
	return nil
}

// Delete marks a user and all their aliases as deleted.
// rlm is the cur of the caller's enclosing crossing function; see UpdateName.
// @ requires u != nil ==> bstored(addressStore, bkeyOf(addressStore, u)) == u
// @ requires u != nil && bstored(addressStore, bkeyOf(addressStore, u)) != u ==> owns(u.username) && owns(u.deleted)
// @ ensures result == nil ==> old(amember(controllers, rlm.Address()))
// @ ensures for each n, x in nameStore where old(x) != nil: x == old(x)
// @ ensures for each a, x in addressStore where old(x) != nil: x == old(x)
func (u *UserData) Delete(_ int, rlm realm) error {
	if !rlm.IsCurrent() {
		return ErrInvalidRealm
	}
	if u.IsDeleted() {
		return ErrUserNotExistOrDeleted
	}

	// Validate caller
	if !controllers.Has(rlm.Address()) {
		return NewErrNotWhitelisted(0, rlm)
	}

	return u.delete()
}

// Validate validates username and address passed in
// Most of the validation is done in the controllers
// This provides more flexibility down the line
func validateName(username string) error {
	if username == "" {
		return ErrEmptyUsername
	}

	if len(username) > maxNameLen {
		return ErrInvalidUsername
	}

	if !reName.MatchString(username) {
		return ErrInvalidUsername
	}

	// Check if the username can be decoded or looks like a valid address
	if address(username).IsValid() || reAddressLookalike.MatchString(username) {
		return ErrNameLikeAddress
	}

	return nil
}



// ResolveName returns the latest UserData of a specific user by name or alias
func ResolveName(name string) (data *UserData, isCurrent bool) {
	raw := nameStore.Get(name)
	if raw == nil {
		return nil, false
	}

	data = raw.(*UserData)
	if data.deleted {
		return nil, false
	}

	return data, name == data.username
}

// ResolveAddress returns the latest UserData of a specific user by address
// @ ensures result != nil ==> bstored(addressStore, bkeyOf(addressStore, result)) == result
func ResolveAddress(addr address) *UserData {
	raw := addressStore.Get(addr.String())
	if raw == nil {
		return nil
	}

	data := raw.(*UserData)
	if data.deleted {
		return nil
	}

	return data
}

// ResolveAny tries to resolve any given string to *UserData
// If the input is not found in the registry in any form, nil is returned
func ResolveAny(input string) (*UserData, bool) {
	addr := address(input)
	if addr.IsValid() {
		return ResolveAddress(addr), true
	}

	return ResolveName(input)
}

// IsNameTaken reports whether the exact-string name exists in nameStore.
// Returns true for any name ever registered, including:
//
//   - active registrations
//   - tombstoned (deleted) users' names — Delete() sets `deleted=true`
//     but does not remove the nameStore entry (anti-revival policy)
//   - old aliases from renames — UpdateName inserts the new name
//     alongside the old; the old key stays (anti-rename-squat policy)
//
// In short: IsNameTaken(name) answers "would RegisterUser(name, _)
// fail with ErrNameTaken?" — same answer for active, deleted, or
// aliased-away names. Pairs with IsCanonicalTaken (canonical-match)
// and ResolveName (active-current-user lookup with full UserData).
//
// No canonicalization is applied. For controllers that want exact-
// match uniqueness without pulling in canonical-collision logic.
func IsNameTaken(name string) bool {
	return nameStore.Has(name)
}

// IsCanonicalTaken reports whether the given name's canonical form is
// already registered. Pass the raw name; canonicalization is applied
// internally. The first return is the original (non-canonical) name
// that owns the canonical key, for UX in collision messages.
//
// When a bypass write (RegisterUserIgnoreCanonical or the bypass path
// through ProposeRegisterUser/ProposeUpdateName) overwrites a prior
// canonical entry, this returns the most-recently-written original.
func IsCanonicalTaken(name string) (existing string, taken bool) {
	v := canonicalStore.Get(Canonicalize(name))
	if v == nil {
		return "", false
	}
	return v.(string), true
}



// canonicalStore maps canonicalized full names to the original name
// that was registered. Keyed by the result of Canonicalize.
//
// Multiple controllers (namereg/v0, future registries, governance,
// genesis bootstrapping) all share this single store via RegisterUser
// and the bypass variant RegisterUserIgnoreCanonical. Cross-controller
// canonical-collision detection is uniform and atomic with the
// nameStore write.
var canonicalStore = bptree.NewBPTree32()

// Canonicalize returns the canonical form of a name. The substitutions
// collapse single-character visual confusables that arise across the
// allowed [a-z0-9] character set, and strip the three separators that
// can sneak between identical alphanumeric runs.
//
//   - {l, i, 1} → i
//   - {0, o}    → o
//   - {-, ., _} → stripped
//   - all other characters unchanged
//
// CONTRACT: stable. Future controllers that want to share this
// canonical namespace MUST use this exact function — do not roll your
// own. Adding new substitutions later is a breaking change because it
// would silently re-key existing entries in canonicalStore.
//
// Input contract: ASCII-only. r/sys/users.validateName already rejects
// non-ASCII at the registration boundary, so by the time a name reaches
// Canonicalize through the standard write path it is guaranteed to be
// ASCII. Direct callers from other realms must honor this contract;
// non-ASCII bytes are passed through as-is and will produce undefined
// collision behavior.
//
// Multi-char confusables (m↔rn, nn↔m, cl↔d) are NOT canonicalized.
// They require fixed-point substring substitution rounds, which is out
// of scope for the unified store.
//
// Pure: no state access. Safe to call from anywhere.
// @ ensures for each k, x in nameStore: x == old(x)
// @ ensures for each k, x in addressStore: x == old(x)
// @ ensures for each k, x in canonicalStore: x == old(x)
// @ ensures forall v any :: {bkeyOf(addressStore, v)} bkeyOf(addressStore, v) == old(bkeyOf(addressStore, v))
func Canonicalize(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	// @ invariant 0 <= i
	// @ invariant for each k, x in nameStore: x == old(x)
	// @ invariant for each k, x in addressStore: x == old(x)
	// @ invariant for each k, x in canonicalStore: x == old(x)
	// @ invariant forall v any :: {bkeyOf(addressStore, v)} bkeyOf(addressStore, v) == old(bkeyOf(addressStore, v))
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch c {
		case 'l', '1':
			b.WriteByte('i')
		case '0':
			b.WriteByte('o')
		case '-', '.', '_':
			// strip
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}



const prefix = "r/sys/users: "

var (
	ErrAlreadyWhitelisted    = errors.New(prefix + "already whitelisted")
	ErrWhitelistRemoveFailed = errors.New(prefix + "failed to remove address from whitelist")

	ErrNameTaken          = errors.New(prefix + "name/Alias already taken")
	ErrCanonicalCollision = errors.New(prefix + "name collides with a confusable variant of an existing name")
	ErrInvalidAddress     = errors.New(prefix + "invalid address")

	ErrEmptyUsername   = errors.New(prefix + "empty username provided")
	ErrNameLikeAddress = errors.New(prefix + "username resembles a gno.land address")
	ErrInvalidUsername = errors.New(prefix + "username must match ^[a-z][a-z0-9]*([_-][a-z0-9]+)*$ (max 64 chars)")

	ErrAlreadyHasName = errors.New(prefix + "username for this address already registered - try creating an Alias")
	ErrDeletedUser    = errors.New(prefix + "cannot register a new username after deleting")

	ErrUserNotExistOrDeleted = errors.New(prefix + "this user does not exist or was deleted")

	// ErrInvalidRealm is returned by controller-gated *UserData mutators
	// when the supplied rlm is not the caller's live cur (i.e.
	// rlm.IsCurrent() is false). Closes Class-2 designation forgery via
	// a stored stale realm value whose .Address() resolves to a
	// whitelisted controller. See docs/resources/gno-security.md.
	ErrInvalidRealm = errors.New(prefix + "rlm is not the caller's live cur")
)

// ErrNotWhitelisted stores the failing caller's realm identity as a
// plain string so the error is a pure data record (no live realm values
// in its fields).
type ErrNotWhitelisted struct {
	Caller string // "CodeRealm{ <addr>, <pkgPath> }" or "UserRealm{ <addr> }" — failed the whitelist check
}

// NewErrNotWhitelisted constructs the error with the caller's realm
// identity captured as a string at construction time. The _ int
// discriminator keeps this non-crossing (a non-crossing function can't
// take a `realm`-named-`cur` first param, so we use the standard
// _ int, rlm realm shape).
func NewErrNotWhitelisted(_ int, caller realm) ErrNotWhitelisted {
	return ErrNotWhitelisted{
		Caller: caller.String(),
	}
}

func (e ErrNotWhitelisted) Error() string {
	return prefix + "caller realm/user does not exist in whitelist: " + e.Caller
}



const initControllerPath = "gno.land/r/sys/users/init"

var controllers = addrset.Set{} // caller whitelist

func init() {
	// auto-whitelist the init controller for bootstrapping for testing chain.
	if chainID := runtime.ChainID(); chainID == "dev" {
		controllers.Add(chain.PackageAddress(initControllerPath))
	}
}

// AddControllerAtGenesis allows adding a controller during chain genesis (height 0).
// This is mostly useful for testing.
// @ ensures runtime.ChainHeight() == 0
func AddControllerAtGenesis(_ realm, addr address) {
	height := runtime.ChainHeight()
	if height > 0 {
		panic("AddControllerAtGenesis can only be called at genesis (height 0)")
	}

	if !addr.IsValid() {
		panic(ErrInvalidAddress)
	}

	controllers.Add(addr)
}

// ProposeNewController allows GovDAO to add a whitelisted caller
func ProposeNewController(cur realm, addr address) dao.ProposalRequest {
	if !addr.IsValid() {
		panic(ErrInvalidAddress)
	}

	cb := func(cur realm) error {
		return addToWhitelist(addr)
	}

	desc := "This proposal adds " + addr.String() + " to `sys/users` realm's callers whitelist."
	return dao.NewProposalRequest("Add Whitelisted Caller to \"sys/users\" Realm", desc, dao.NewSimpleExecutor(0, cur, cb, ""))
}

// ProposeControllerRemoval allows GovDAO to add a whitelisted caller
func ProposeControllerRemoval(cur realm, addr address) dao.ProposalRequest {
	if !addr.IsValid() {
		panic(ErrInvalidAddress)
	}

	cb := func(cur realm) error {
		return deleteFromWhitelist(addr)
	}

	desc := "This proposal removes " + addr.String() + " from `sys/users` realm's callers whitelist."
	return dao.NewProposalRequest("Remove Whitelisted Caller From \"sys/users\" Realm", desc, dao.NewSimpleExecutor(0, cur, cb, ""))
}

// ProposeControllerAdditionAndRemoval allows GovDAO to add a new caller and remove an old caller in the same proposal.
func ProposeControllerAdditionAndRemoval(cur realm, toAdd, toRemove address) dao.ProposalRequest {
	if !toAdd.IsValid() || !toRemove.IsValid() {
		panic(ErrInvalidAddress)
	}

	cb := func(cur realm) error {
		return applyControllerSwap(toAdd, toRemove)
	}

	desc := ufmt.Sprintf(
		"This proposal adds %s and removes %s from `sys/users` realm's callers whitelist.",
		toAdd,
		toRemove,
	)
	return dao.NewProposalRequest("Add and Remove Whitelisted Callers From \"sys/users\" Realm", desc, dao.NewSimpleExecutor(0, cur, cb, ""))
}

// applyControllerSwap is the callback body of ProposeControllerAdditionAndRemoval,
// extracted so it can be unit-tested without driving the full GovDAO flow.
//
// The desired end state is "toAdd is in the whitelist AND toRemove is out".
// Both operations are made idempotent so the swap doesn't silently no-op when
// the chain state has drifted between proposal creation and execution:
//
//   - If toAdd is already whitelisted, treat addToWhitelist's
//     ErrAlreadyWhitelisted as benign and continue to the remove step.
//   - If toRemove is already absent, treat deleteFromWhitelist's
//     ErrNotWhitelisted as benign and return success.
//
// Without this idempotency, the original code returned early on an "already
// whitelisted" toAdd and skipped the remove entirely — a swap proposal could
// pass governance and silently leave the old controller active. (audit
// finding #6)
func applyControllerSwap(toAdd, toRemove address) error {
	if err := addToWhitelist(toAdd); err != nil && err != ErrAlreadyWhitelisted {
		return err
	}
	if err := deleteFromWhitelist(toRemove); err != nil {
		if _, alreadyOut := err.(ErrNotWhitelisted); !alreadyOut {
			return err
		}
	}
	return nil
}

// ProposeRegisterUser allows GovDAO to register a name without checking
// controllers. The executor closure runs with ignoreCanonical=true (decision
// #3): DAO grants always bypass canonical-collision detection. Voters see
// any collision in the proposal description and can vote NO if unintended.
func ProposeRegisterUser(cur realm, name string, addr address) dao.ProposalRequest {
	// Validate the name and address now, even though registerUser will validate again
	if err := validateName(name); err != nil {
		panic(err.Error())
	}
	if !addr.IsValid() {
		panic(ErrInvalidAddress)
	}

	desc := "This proposal registers " + name + " with address " + addr.String() + " in `sys/users`."
	if existing, taken := IsCanonicalTaken(name); taken && existing != name {
		desc += "\n\nCANONICAL COLLISION: this name's canonical form matches the existing registration of `" +
			existing + "`. DAO grants bypass canonical-collision detection — the proposal will succeed if voted in. " +
			"If the collision is unintended, vote NO."
	}

	cb := func(cur realm) error {
		return registerUser(cur, name, addr, true) // bypass canonical (decision #3)
	}

	return dao.NewProposalRequest("Register User to \"sys/users\" Realm", desc, dao.NewSimpleExecutor(0, cur, cb, ""))
}

// ProposeUpdateName allows GovDAO to update a name with an alias without
// checking controllers. Like ProposeRegisterUser, the executor runs with
// ignoreCanonical=true (decision #3).
func ProposeUpdateName(cur realm, addr address, newName string) dao.ProposalRequest {
	if !addr.IsValid() {
		panic(ErrInvalidAddress)
	}
	if err := validateName(newName); err != nil {
		panic(err.Error())
	}

	desc := "This proposal updates address " + addr.String() + " with alias " + newName + " in `sys/users`."
	if existing, taken := IsCanonicalTaken(newName); taken && existing != newName {
		desc += "\n\nCANONICAL COLLISION: the new alias's canonical form matches the existing registration of `" +
			existing + "`. DAO grants bypass canonical-collision detection — the proposal will succeed if voted in. " +
			"If the collision is unintended, vote NO."
	}

	cb := func(cur realm) error {
		data := ResolveAddress(addr)
		if data == nil {
			return ErrUserNotExistOrDeleted
		}
		return data.updateName(newName, true) // bypass canonical (decision #3)
	}

	return dao.NewProposalRequest("Update Name Alias in \"sys/users\" Realm", desc, dao.NewSimpleExecutor(0, cur, cb, ""))
}

// ProposeDeleteUser allows GovDAO to delete a user without checking controllers
func ProposeDeleteUser(cur realm, addr address) dao.ProposalRequest {
	if !addr.IsValid() {
		panic(ErrInvalidAddress)
	}

	cb := func(cur realm) error {
		data := ResolveAddress(addr)
		if data == nil {
			return ErrUserNotExistOrDeleted
		}
		return data.delete()
	}

	desc := "This proposal deletes the user with address " + addr.String() + " in `sys/users`."
	return dao.NewProposalRequest("Delete User in \"sys/users\" Realm", desc, dao.NewSimpleExecutor(0, cur, cb, ""))
}

// IsController reports whether the given address is currently in the
// controller whitelist. Returns the same boolean that gating checks
// (RegisterUser, UpdateName, Delete) use internally — useful for
// off-chain monitoring and for governance proposals to inspect state
// before voting.
func IsController(addr address) bool {
	return controllers.Has(addr)
}

// Helpers

func deleteFromWhitelist(addr address) error {
	if !controllers.Has(addr) {
		return ErrNotWhitelisted{Caller: "UserRealm{ " + addr.String() + " }"}
	}

	if ok := controllers.Remove(addr); !ok {
		return ErrWhitelistRemoveFailed
	}

	return nil
}

func addToWhitelist(newCaller address) error {
	if !controllers.Add(newCaller) {
		return ErrAlreadyWhitelisted
	}

	return nil
}

