// Verified client contracts for gno.land/p/aib/authority/v0
// (backed by machine-verified examples/aib-ibc/p_authority_v0.spec.gno).

use "std/chain"

predicate Auth(a *authority.Authority)

pure func authMember(a *authority.Authority, addr address) bool
  requires a != nil && acc(Auth(a), wildcard)

pure func authSize(a *authority.Authority) int
  requires a != nil && acc(Auth(a), wildcard)
  ensures  result >= 1

assume func authority.New(deployer address) *authority.Authority
  ensures result != nil && acc(Auth(result))
  ensures authMember(result, chain.PackageAddress("gno.land/r/gov/dao"))
  ensures deployer != "" ==> authMember(result, deployer)
  ensures authSize(result) >= 1

assume func authority.NewWithMembers(members []address) *authority.Authority
  requires members != nil && readsAll(members, 1/2) && len(members) <= cap(members)
  ensures  readsAll(members, 1/2) && len(members) <= cap(members)
  ensures  result != nil && acc(Auth(result))
  ensures  authSize(result) >= 1
  ensures  len(members) >= 1 ==> authMember(result, members[0])
  ensures  len(members) >= 2 ==> authMember(result, members[1])

assume func (a *authority.Authority) Assert(_ int, rlm realm, op string)
  requires a != nil && acc(Auth(a), 1/2)
  ensures  acc(Auth(a), 1/2)
  ensures  authMember(a, rlm.Previous().Address())
  ensures  authSize(a) == old(authSize(a))
  ensures  forall b address :: {authMember(a, b)} authMember(a, b) == old(authMember(a, b))

assume func (a *authority.Authority) AddMember(_ int, rlm realm, addr address)
  requires a != nil && acc(Auth(a))
  ensures  acc(Auth(a))
  ensures  addr != ""
  ensures  authMember(a, addr)
  ensures  forall b address :: {authMember(a, b)} b != addr ==> authMember(a, b) == old(authMember(a, b))
  ensures  authSize(a) == old(authSize(a)) + ite(!old(authMember(a, addr)), 1, 0)
  ensures  authSize(a) >= 1

assume func (a *authority.Authority) RemoveMember(_ int, rlm realm, addr address)
  requires a != nil && acc(Auth(a))
  ensures  acc(Auth(a))
  ensures  old(authMember(a, rlm.Previous().Address()))
  ensures  old(authMember(a, addr))
  ensures  old(authSize(a)) > 1
  ensures  !authMember(a, addr)
  ensures  forall b address :: {authMember(a, b)} b != addr ==> authMember(a, b) == old(authMember(a, b))
  ensures  authSize(a) == old(authSize(a)) - 1
  ensures  authSize(a) >= 1

assume pure func (a *authority.Authority) IsMember(addr address) bool
  requires a != nil && acc(Auth(a), wildcard)
  ensures  result == authMember(a, addr)

assume func (a *authority.Authority) Members() []address
  requires a != nil && acc(Auth(a), 1/2)
  ensures  acc(Auth(a), 1/2)
  ensures  result != nil
