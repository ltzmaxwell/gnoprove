// Composed specification exported from verified package access (v1).
// Every contract below was machine-verified before export.

assume func access.SetRoleAddress(cur realm, roleName string, roleAddress address)
  ensures  cur.Previous().Address() == chain.PackageAddress("gno.land/r/gnoswap/rbac/v1")
  ensures  strings.TrimSpace(roleName) != ""
  ensures  roleAddress != address("") && roleAddress.IsValid()

assume func access.RemoveRole(cur realm, roleName string)
  ensures  cur.Previous().Address() == chain.PackageAddress("gno.land/r/gnoswap/rbac/v1")
  ensures  strings.TrimSpace(roleName) != ""

assume func access.IsAuthorized(role string, caller address) bool
  ensures  true

assume func access.GetAddress(role string) (address, bool)
  ensures  !res1 ==> res0 == address("")

assume func access.GetRoleAddresses() map[string]address
  ensures  result != nil && acc(result)

assume func access.MustGetAddress(role string) address
  ensures  true

assume func access.AssertIsRlmCurrent(a0 int, rlm realm)
  ensures  rlm.IsCurrent()

assume func access.AssertIsAdminOrGovernance(caller address)
  ensures  true

assume func access.AssertIsAdmin(caller address)
  ensures  true

assume func access.AssertIsGovernance(caller address)
  ensures  true

assume func access.AssertIsGovStaker(caller address)
  ensures  true

assume func access.AssertIsRouter(caller address)
  ensures  true

assume func access.AssertIsPool(caller address)
  ensures  true

assume func access.AssertIsPosition(caller address)
  ensures  true

assume func access.AssertIsStaker(caller address)
  ensures  true

assume func access.AssertIsLaunchpad(caller address)
  ensures  true

assume func access.AssertIsEmission(caller address)
  ensures  true

assume func access.AssertIsProtocolFee(caller address)
  ensures  true

assume func access.AssertIsGovXGNS(caller address)
  ensures  true

assume func access.AssertIsAuthorized(roleName string, caller address)
  ensures  true

assume func access.AssertHasAnyRole(caller address, roleNames ...string)
  requires readsAll(roleNames, 3/4)
  ensures  readsAll(roleNames, 1/2)

assume func access.AssertIsValidAddress(addr address)
  ensures  addr.IsValid()

