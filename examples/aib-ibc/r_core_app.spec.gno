// Sidecar formal specification for gno.land/r/aib/ibc/core/app.gno
// (unmodified All in Bits IBC core application registration & pause realm file,
// allinbits/gno-realms@60d6e5f).
//
// Proves Tier 1 port-ownership, trusted-namespace activation, and pause
// invariants across 8 core functions of app.gno (the other 4 — ApproveApp,
// RejectApp, rejectApp, UnpauseApp — cross a sibling-file or bptree re-entry
// boundary in single-file mode and are excluded via -func / -partial):
//   - RegisterApp:
//     * rejects user calls (!cur.Previous().IsUser())
//     * forbids overwriting any active port (!old(has(store.routes, portID)))
//     * trusted namespace ("gno.land/r/aib/") activates immediately in
//       store.routes[portID] with caller PkgPath, Address, and Paused == false
//     * NOT PROVED: untrusted-namespace non-activation (!has(store.routes, portID))
//       and pendingApps queuing (inBSet(store.pendingApps, ...)), because
//       store.pendingApps.Set calls bptree and triggers conservative re-entry
//       havoc over store.routes and store.pendingApps in single-file mode.
//       A broken copy that activates untrusted callers still verifies.
//   - AppPkgPath / IsAppPending / pendingKey / IsAppPaused: exact read semantics
//   - PauseApp / pauseApp: gated by auth.Assert, requires registered port, sets Paused = true
//   - setAppPaused: rejects unregistered port, updates Paused while preserving
//     all other routes
package core

// @ use "aib/authority_client"
// @ use "aib/bptree_iter"
// @ use "aib/core_admin_sibling"
// @ use "aib/host_client"
// @ use "aib/ufmt"
// @ use "std/chain"
// @ use "std/realm"
// @ use "std/strings"

// @ requires store != nil && acc(store.routes) && store.routes != nil && owned(store.routes) && acc(store.pendingApps, 1/2) && store.pendingApps != nil && acc(BSetTree(store.pendingApps))
// @ ensures  acc(store.routes) && acc(store.pendingApps, 1/2) && acc(BSetTree(store.pendingApps))
// @ ensures  !cur.Previous().IsUser()
// @ ensures  !old(has(store.routes, portID))
// @ ensures  strings.HasPrefix(cur.Previous().PkgPath(), trustedAppPrefix) ==> has(store.routes, portID) && store.routes[portID].PkgPath == cur.Previous().PkgPath() && store.routes[portID].Address == cur.Previous().Address() && !store.routes[portID].Paused
func RegisterApp(cur realm, portID string, a app.IBCApp)

// Excluded from -func (not verified in single-file mode):
//   - ApproveApp, UnpauseApp: call sibling assertGovernance while holding store.routes (app.IBCApp).
//   - RejectApp, rejectApp: cross bptree re-entry havoc in single-file mode.

// @ requires store != nil && acc(store.routes, 1/2) && store.routes != nil
// @ ensures  store != nil && acc(store.routes, 1/2) && store.routes != nil
// @ ensures  !has(store.routes, portID) ==> result == ""
// @ ensures  has(store.routes, portID) ==> result == store.routes[portID].PkgPath
func AppPkgPath(portID string) string

// @ requires store != nil && acc(store.pendingApps, 1/2) && store.pendingApps != nil && acc(BSetTree(store.pendingApps), 1/2)
// @ ensures  acc(store.pendingApps, 1/2) && acc(BSetTree(store.pendingApps), 1/2)
// @ ensures  result == old(inBSet(store.pendingApps, portID + ":" + pkgPath))
func IsAppPending(portID, pkgPath string) bool

// @ ensures result == portID + ":" + pkgPath
func pendingKey(portID, pkgPath string) string

// @ requires auth != nil && acc(Auth(auth), 1/2)
// @ requires store != nil && acc(store.routes) && store.routes != nil && owned(store.routes)
// @ ensures  auth != nil && acc(Auth(auth), 1/2) && store != nil && acc(store.routes) && store.routes != nil && owned(store.routes)
// @ ensures  authMember(auth, callerOf(cur))
// @ ensures  has(store.routes, portID) && store.routes[portID].Paused
func PauseApp(cur realm, portID string)

// @ requires auth != nil && acc(Auth(auth), 1/2)
// @ requires store != nil && acc(store.routes) && store.routes != nil && owned(store.routes)
// @ ensures  auth != nil && acc(Auth(auth), 1/2) && store != nil && acc(store.routes) && store.routes != nil && owned(store.routes)
// @ ensures  authMember(auth, callerOf(rlm))
// @ ensures  has(store.routes, portID) && store.routes[portID].Paused
func pauseApp(_ int, rlm realm, portID string)

// @ requires store != nil && acc(store.routes, 1/2) && store.routes != nil
// @ ensures  store != nil && acc(store.routes, 1/2) && store.routes != nil
// @ ensures  result == (has(store.routes, portID) && store.routes[portID].Paused)
func IsAppPaused(portID string) bool

// @ requires store != nil && acc(store.routes) && store.routes != nil && owned(store.routes)
// @ ensures  store != nil && acc(store.routes) && store.routes != nil && owned(store.routes)
// @ ensures  old(has(store.routes, portID)) && has(store.routes, portID)
// @ ensures  store.routes[portID].Paused == paused
// @ ensures  forall k string :: {has(store.routes, k)} has(store.routes, k) == old(has(store.routes, k))
func setAppPaused(portID string, paused bool)
