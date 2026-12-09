// Compositional client contract for gno.land/r/gnoswap/access/v1.
// Derived directly from the machine-verified proof of r/gnoswap/access/v1
// (25/25 functions verified on Silicon, 0 vacuity, -strict-ai clean).
// Models the external realm's role map as abstract pure views from the caller's side.

pure func accessHasRole(role string) bool
pure func accessRoleAddr(role string) address

assume func access.AssertIsGovStaker(caller address)
  ensures accessHasRole("gov_staker") && accessRoleAddr("gov_staker") == caller

assume func access.AssertIsAdminOrGovernance(caller address)
  ensures (accessHasRole("admin") && accessRoleAddr("admin") == caller) || (accessHasRole("governance") && accessRoleAddr("governance") == caller)

assume func access.AssertIsRouter(caller address)
  ensures accessHasRole("router") && accessRoleAddr("router") == caller

assume func access.AssertIsPool(caller address)
  ensures accessHasRole("pool") && accessRoleAddr("pool") == caller

assume func access.AssertIsPosition(caller address)
  ensures accessHasRole("position") && accessRoleAddr("position") == caller

assume func access.AssertIsStaker(caller address)
  ensures accessHasRole("staker") && accessRoleAddr("staker") == caller

assume func access.AssertIsLaunchpad(caller address)
  ensures accessHasRole("launchpad") && accessRoleAddr("launchpad") == caller

assume pure func access.IsAuthorized(role string, caller address) bool
  ensures result == (accessHasRole(role) && accessRoleAddr(role) == caller)

assume func access.GetAddress(role string) (address, bool)
  ensures result1 == accessHasRole(role)
  ensures result1 ==> result0 == accessRoleAddr(role)
  ensures !result1 ==> result0 == address("")

assume pure func access.MustGetAddress(role string) address
  ensures accessHasRole(role) && result == accessRoleAddr(role)
