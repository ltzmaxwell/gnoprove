// Sidecar formal specification for gno.land/r/aib/ibc/core/admin.gno
// (unmodified All in Bits IBC core realm administration & security gates,
// allinbits/gno-realms@60d6e5f).
//
// Proves Tier 1 access-control, authority-preservation, pause, relayer, and
// client-retirement invariants across all 23 functions of admin.gno:
//   - init: initializes non-nil auth containing both IBCGovPath and GovDAO
//   - assertGovernance: strictly enforces cur.Previous().PkgPath() == IBCGovPath
//   - Loosening operations (AddAuthorityMember, RemoveAuthorityMember, AddRelayer,
//     RemoveRelayer, Unpause, RetireClient, RetireClientPort): exclusively callable
//     by IBCGovPath (so no loosening change can bypass ibcgov's 7-day delay)
//   - AddAuthorityMember / RemoveAuthorityMember:
//     * RemoveAuthorityMember refuses removing IBCGovPath
//     * Both preserve IBCGovPath membership, authSize >= 1, paused, and all other members
//   - AddRelayer / RemoveRelayer:
//     * Proved: IBCGovPath governance gate (cur.Previous().PkgPath() == IBCGovPath).
//     * NOT PROVED: post-call relayer membership effect (inBSet / !inBSet),
//       because bptree.Set/Remove triggers conservative re-entry havoc due to
//       client.gno:35 passing a closure to bptree.Iterate. A broken copy where
//       AddRelayer removes instead of adding still verifies.
//   - Tightening operations (Pause / pause): gated by auth.Assert (GovDAO or ibcgov),
//     sets paused = true
//   - Unpause: gated by IBCGovPath, clears paused = false
//   - Paused / ensureNotPaused: exact global pause checks
//   - RetireClient / RetireClientPort:
//     * Proved: IBCGovPath governance gate, client exists (old(store.getClient) != nil),
//       and pre-call non-retirement (!old(inBSet(store.retired, ...))).
//     * NOT PROVED: post-call retirement effect (inBSet(store.retired, ...)),
//       because store.retired.Set triggers bptree re-entry havoc. A broken copy
//       that omits store.retired.Set still verifies.
//   - IsClientRetired / IsClientRetiredFor / ensureNotRetired: exact
//     whole-client and clientID|port retirement lookups and whole-client guard.
//   - IsClientRetiredAny: proves one-way implication inBSet(store.retired, clientID) ==> result
//     only (NOT biconditional iff; returning true unconditionally still verifies).
//   - ensureNotRetiredFor: proves whole-client guard !inBSet(store.retired, clientID)
//     only (NOT per-port retirement checks over the payloads loop).
//   - Relayers / ensureAuthorizedRelayer / ensureRelayerFor:
//     * Proved: result == originCaller() (and non-nil slice on Relayers).
//     * NOT PROVED: relayer whitelist membership enforcement (bsetSize == 0 ||
//       inBSet(relayers, ...)), because bptree.Size/Has trigger conservative
//       re-entry havoc between calls. Deleting the whitelist check still verifies.
package core

// @ use "aib/authority_client"
// @ use "aib/bptree_iter"
// @ use "aib/core_store"
// @ use "aib/ufmt"
// @ use "chain/runtime"
// @ use "std/chain"
// @ use "std/realm"

// @ ensures auth != nil && acc(Auth(auth))
// @ ensures authMember(auth, chain.PackageAddress(IBCGovPath))
// @ ensures authMember(auth, chain.PackageAddress("gno.land/r/gov/dao"))
func init(cur realm)

// @ ensures cur.Previous().PkgPath() == IBCGovPath
func assertGovernance(cur realm, op string)

// @ requires auth != nil && acc(Auth(auth))
// @ requires authMember(auth, chain.PackageAddress(IBCGovPath))
// @ ensures  auth != nil && acc(Auth(auth))
// @ ensures  cur.Previous().PkgPath() == IBCGovPath
// @ ensures  addr != ""
// @ ensures  authMember(auth, addr)
// @ ensures  authMember(auth, chain.PackageAddress(IBCGovPath))
// @ ensures  forall b address :: {authMember(auth, b)} b != addr ==> authMember(auth, b) == old(authMember(auth, b))
// @ ensures  paused == old(paused)
func AddAuthorityMember(cur realm, addr address)

// @ requires auth != nil && acc(Auth(auth))
// @ requires authMember(auth, chain.PackageAddress(IBCGovPath))
// @ ensures  auth != nil && acc(Auth(auth))
// @ ensures  cur.Previous().PkgPath() == IBCGovPath
// @ ensures  addr != chain.PackageAddress(IBCGovPath)
// @ ensures  old(authMember(auth, addr))
// @ ensures  !authMember(auth, addr)
// @ ensures  authMember(auth, chain.PackageAddress(IBCGovPath))
// @ ensures  forall b address :: {authMember(auth, b)} b != addr ==> authMember(auth, b) == old(authMember(auth, b))
// @ ensures  paused == old(paused)
func RemoveAuthorityMember(cur realm, addr address)

// @ requires auth != nil && acc(Auth(auth), 1/2)
// @ ensures  auth != nil && acc(Auth(auth), 1/2)
// @ ensures  result != nil
func AuthorityMembers() []address

// @ requires auth != nil && acc(Auth(auth), 1/2)
// @ ensures  auth != nil && acc(Auth(auth), 1/2)
// @ ensures  result == authMember(auth, addr)
func IsAuthorityMember(addr address) bool

// @ requires relayers != nil && acc(BSetTree(relayers))
// @ ensures  acc(BSetTree(relayers))
// @ ensures  cur.Previous().PkgPath() == IBCGovPath
func AddRelayer(cur realm, addr address)

// @ requires relayers != nil && acc(BSetTree(relayers))
// @ ensures  acc(BSetTree(relayers))
// @ ensures  cur.Previous().PkgPath() == IBCGovPath
func RemoveRelayer(cur realm, addr address)

// @ requires relayers != nil && acc(BSetTree(relayers), 1/2)
// @ ensures  acc(BSetTree(relayers), 1/2)
// @ ensures  result != nil
func Relayers() []address

// @ requires auth != nil && acc(Auth(auth), 1/2)
// @ ensures  auth != nil && acc(Auth(auth), 1/2)
// @ ensures  authMember(auth, callerOf(cur))
// @ ensures  paused
func Pause(cur realm)

// @ requires auth != nil && acc(Auth(auth), 1/2)
// @ ensures  auth != nil && acc(Auth(auth), 1/2)
// @ ensures  authMember(auth, callerOf(rlm))
// @ ensures  paused
func pause(_ int, rlm realm)

// @ ensures cur.Previous().PkgPath() == IBCGovPath
// @ ensures !paused
func Unpause(cur realm)

// @ ensures result == paused
func Paused() bool

// @ ensures !paused
func ensureNotPaused()

// @ requires store != nil && acc(store.retired, 1/2) && store.retired != nil && acc(BSetTree(store.retired))
// @ requires acc(store.clientByID, 1/2)
// @ ensures  store != nil && acc(store.retired, 1/2) && acc(BSetTree(store.retired))
// @ ensures  acc(store.clientByID, 1/2)
// @ ensures  cur.Previous().PkgPath() == IBCGovPath
// @ ensures  old(store.getClient(clientID)) != nil
// @ ensures  !old(inBSet(store.retired, clientID))
func RetireClient(cur realm, clientID string)

// @ requires store != nil && acc(store.retired, 1/2) && store.retired != nil && acc(BSetTree(store.retired), 1/2)
// @ ensures  store != nil && acc(store.retired, 1/2) && store.retired != nil && acc(BSetTree(store.retired), 1/2)
// @ ensures  result == inBSet(store.retired, clientID)
func IsClientRetired(clientID string) bool

// @ requires store != nil && acc(store.retired, 1/2) && store.retired != nil && acc(BSetTree(store.retired))
// @ requires acc(store.clientByID, 1/2)
// @ ensures  store != nil && acc(store.retired, 1/2) && acc(BSetTree(store.retired))
// @ ensures  acc(store.clientByID, 1/2)
// @ ensures  cur.Previous().PkgPath() == IBCGovPath
// @ ensures  old(store.getClient(clientID)) != nil
// @ ensures  !old(inBSet(store.retired, clientID)) && !old(inBSet(store.retired, clientID + "|" + port))
func RetireClientPort(cur realm, clientID, port string)

// @ requires store != nil && acc(store.retired, 1/2) && store.retired != nil && acc(BSetTree(store.retired), 1/2)
// @ ensures  store != nil && acc(store.retired, 1/2) && store.retired != nil && acc(BSetTree(store.retired), 1/2)
// @ ensures  inBSet(store.retired, clientID) ==> result
func IsClientRetiredAny(clientID string) bool

// @ requires store != nil && acc(store.retired, 1/2) && store.retired != nil && acc(BSetTree(store.retired), 1/2)
// @ ensures  store != nil && acc(store.retired, 1/2) && store.retired != nil && acc(BSetTree(store.retired), 1/2)
// @ ensures  result == (inBSet(store.retired, clientID) || inBSet(store.retired, clientID + "|" + port))
func IsClientRetiredFor(clientID, port string) bool

// @ requires store != nil && acc(store.retired, 1/2) && store.retired != nil && acc(BSetTree(store.retired), 1/2)
// @ ensures  store != nil && acc(store.retired, 1/2) && store.retired != nil && acc(BSetTree(store.retired), 1/2)
// @ ensures  !inBSet(store.retired, clientID)
func ensureNotRetired(clientID string)

// @ requires store != nil && acc(store.retired, 1/2) && store.retired != nil && acc(BSetTree(store.retired), 1/2)
// @ requires readsAll(payloads, 1/2)
// @ ensures  store != nil && acc(store.retired, 1/2) && store.retired != nil && acc(BSetTree(store.retired), 1/2)
// @ ensures  readsAll(payloads, 1/2)
// @ ensures  !inBSet(store.retired, clientID)
func ensureNotRetiredFor(clientID string, payloads []types.Payload, received bool) {
	// @ invariant store != nil && acc(store.retired, 1/2) && store.retired != nil && acc(BSetTree(store.retired), 1/2)
	// @ invariant readsAll(payloads, 1/2)
	// @ invariant !inBSet(store.retired, clientID)
	for {
	}
}

// @ requires relayers != nil && acc(BSetTree(relayers), 1/2)
// @ ensures  acc(BSetTree(relayers), 1/2)
// @ ensures  result == originCaller()
func ensureAuthorizedRelayer() address

// @ requires relayers != nil && acc(BSetTree(relayers), 1/2)
// @ requires store != nil && acc(store.clientByID, 1/2)
// @ requires store.getClient(clientID) != nil ==> acc(store.getClient(clientID).router, 1/2)
// @ ensures  acc(BSetTree(relayers), 1/2) && store != nil && acc(store.clientByID, 1/2)
// @ ensures  store.getClient(clientID) != nil ==> acc(store.getClient(clientID).router, 1/2)
// @ ensures  result == originCaller()
func ensureRelayerFor(clientID string) address
