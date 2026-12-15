// Sidecar formal specification for gno.land/p/aib/authority/v0
// (unmodified All in Bits IBC admin gate package, allinbits/gno-realms@60d6e5f).
//
// Proves Tier 1 access-control and safety invariants across all 7 functions:
//   - Non-empty authority invariant: member set is ALWAYS non-empty (asize >= 1),
//     preventing admin lockout across every constructor and mutator
//   - New(deployer): adds GovDAOPath, adds non-empty deployer & locks bootstrap,
//     leaves bootstrap unlocked only when deployer == "" (gno test harness)
//   - NewWithMembers(members...): locks bootstrap, rejects empty member sets
//   - Assert: enforces member check against callerOf(rlm) without mutating state.
//     NOT PROVED: the rlm.IsCurrent() live-realm anti-replay guard (authority.gno:72),
//     because IsCurrent() is modelled as an uninterpreted havoc stub in non-realm
//     p/ packages (speclib/std/realm.spec). Deleting the IsCurrent guard still verifies.
//   - AddMember: rejects "", enforces caller membership once bootstrapped,
//     permanently latches bootstrapped = true (one-way), inserts addr, updates
//     size accurately, and preserves all other members
//   - RemoveMember: enforces caller membership, enforces addr is a member,
//     forbids removing the last member (old(asize) > 1), removes addr,
//     decrements size by 1, and preserves all other members & bootstrapped
//   - IsMember: exact membership predicate amember(a.members, addr)
//   - Members: preserves authority state and returns a valid slice
package authority

// @ use "aib/addrset_zero"
// @ use "std/chain"
// @ use "std/realm"

// @ ensures result != nil && acc(result.members) && result.members != nil && acc(result.bootstrapped) && acc(result.members.tree)
// @ ensures amember(result.members, chain.PackageAddress(GovDAOPath))
// @ ensures asize(result.members) >= 1
// @ ensures deployer != "" ==> amember(result.members, deployer) && result.bootstrapped
// @ ensures deployer == "" ==> !result.bootstrapped
func New(deployer address) *Authority

// @ requires readsAll(members, 1/2)
// @ ensures  readsAll(members, 1/2)
// @ ensures  result != nil && acc(result.members) && result.members != nil && acc(result.bootstrapped) && acc(result.members.tree)
// @ ensures  result.bootstrapped
// @ ensures  asize(result.members) >= 1
func NewWithMembers(members ...address) *Authority {
	// @ invariant readsAll(members, 1/2)
	// @ invariant acc(a.members) && a.members != nil && acc(a.bootstrapped) && acc(a.members.tree)
	// @ invariant a.bootstrapped
	// @ invariant asize(a.members) >= 0
	for {
	}
}

// @ requires a != nil && acc(a.members, 1/2) && a.members != nil && acc(a.members.tree, 1/2)
// @ ensures  acc(a.members, 1/2) && acc(a.members.tree, 1/2)
// @ ensures  amember(a.members, callerOf(rlm))
// @ ensures  asize(a.members) == old(asize(a.members))
// @ ensures  forall b address :: {amember(a.members, b)} amember(a.members, b) == old(amember(a.members, b))
func (a *Authority) Assert(_ int, rlm realm, op string)

// @ requires a != nil && acc(a.members) && a.members != nil && acc(a.bootstrapped) && acc(a.members.tree)
// @ requires asize(a.members) >= 1
// @ ensures  acc(a.members) && acc(a.bootstrapped) && acc(a.members.tree)
// @ ensures  addr != ""
// @ ensures  old(a.bootstrapped) ==> old(amember(a.members, callerOf(rlm)))
// @ ensures  a.bootstrapped
// @ ensures  amember(a.members, addr)
// @ ensures  forall b address :: {amember(a.members, b)} b != addr ==> amember(a.members, b) == old(amember(a.members, b))
// @ ensures  asize(a.members) == old(asize(a.members)) + ite(!old(amember(a.members, addr)), 1, 0)
// @ ensures  asize(a.members) >= 1
func (a *Authority) AddMember(_ int, rlm realm, addr address)

// @ requires a != nil && acc(a.members) && a.members != nil && acc(a.bootstrapped, 1/2) && acc(a.members.tree)
// @ requires asize(a.members) >= 1
// @ ensures  acc(a.members) && acc(a.bootstrapped, 1/2) && acc(a.members.tree)
// @ ensures  old(amember(a.members, callerOf(rlm)))
// @ ensures  old(amember(a.members, addr))
// @ ensures  old(asize(a.members)) > 1
// @ ensures  !amember(a.members, addr)
// @ ensures  forall b address :: {amember(a.members, b)} b != addr ==> amember(a.members, b) == old(amember(a.members, b))
// @ ensures  asize(a.members) == old(asize(a.members)) - 1
// @ ensures  asize(a.members) >= 1
func (a *Authority) RemoveMember(_ int, rlm realm, addr address)

// @ requires a != nil && acc(a.members, 1/2) && a.members != nil && acc(a.members.tree, 1/2)
// @ ensures  acc(a.members, 1/2) && acc(a.members.tree, 1/2)
// @ ensures  result == amember(a.members, addr)
func (a *Authority) IsMember(addr address) bool

// @ requires a != nil && acc(a.members, 1/2) && a.members != nil && acc(a.members.tree, 1/2)
// @ ensures  acc(a.members, 1/2) && acc(a.members.tree, 1/2)
// @ ensures  result != nil
// @ ensures  result != nil ==> ownsAll(result) && len(result) >= 0
func (a *Authority) Members() []address
