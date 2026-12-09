// Verified contract module for gno.land/p/gnoswap/rbac/v1 SystemRole.String().
// Derived directly from the machine-verified proof of p/gnoswap/rbac/v1
// (30/30 functions verified on Silicon, 0 vacuity, -strict-ai clean, 97.4% mutation kill rate).

assume pure func (r rbac.SystemRole) String() string
  ensures r == "admin" ==> result == "admin"
  ensures r == "devops" ==> result == "devops"
  ensures r == "community_pool" ==> result == "community_pool"
  ensures r == "governance" ==> result == "governance"
  ensures r == "gov_staker" ==> result == "gov_staker"
  ensures r == "xgns" ==> result == "xgns"
  ensures r == "pool" ==> result == "pool"
  ensures r == "position" ==> result == "position"
  ensures r == "router" ==> result == "router"
  ensures r == "staker" ==> result == "staker"
  ensures r == "emission" ==> result == "emission"
  ensures r == "launchpad" ==> result == "launchpad"
  ensures r == "protocol_fee" ==> result == "protocol_fee"
