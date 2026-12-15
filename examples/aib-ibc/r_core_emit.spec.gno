// Sidecar formal specification for gno.land/r/aib/ibc/core/emit.gno
// (unmodified All in Bits IBC core anti-forgery event-emission proxy gates,
// allinbits/gno-realms@60d6e5f).
//
// Proves proxy-realm gate invocation across all 11 exported Emit* entrypoints,
// CONDITIONAL ON THE ASSUMED CONTRACT OF sibling assertProxyRealm
// (speclib/aib/core_emit_deps.spec, defined in upgrade.gno:152-156):
//   - Every Emit* entrypoint establishes rlm.PkgPath() == corePkgPath by
//     calling assertProxyRealm(0, rlm).
//   - NOT PROVED here: the body of assertProxyRealm itself (in upgrade.gno).
//     Emptying assertProxyRealm's body in upgrade.gno still verifies emit.gno
//     in single-file mode because its contract is an unchecked premise.
package core

// @ use "aib/core_emit_deps"
// @ use "aib/ufmt"
// @ use "std/chain"
// @ use "std/realm"

// @ ensures rlm.PkgPath() == corePkgPath
func EmitCreateClient(_ int, rlm realm, clientID, clientType, consensusHeights string)

// @ ensures rlm.PkgPath() == corePkgPath
func EmitUpdateClient(_ int, rlm realm, clientID, clientType, consensusHeights string)

// @ ensures rlm.PkgPath() == corePkgPath
func EmitSubmitMisbehaviour(_ int, rlm realm, clientID, clientType string)

// @ ensures rlm.PkgPath() == corePkgPath
func EmitUpgradeClient(_ int, rlm realm, clientID, clientType, consensusHeight string)

// @ ensures rlm.PkgPath() == corePkgPath
func EmitRecoverClient(_ int, rlm realm, subjectClientID, substituteClientID, clientType string)

// @ ensures rlm.PkgPath() == corePkgPath
func EmitMigrateClient(_ int, rlm realm, clientID, clientType, migration string)

// @ ensures rlm.PkgPath() == corePkgPath
func EmitSendPacket(_ int, rlm realm, packet types.Packet)

// @ ensures rlm.PkgPath() == corePkgPath
func EmitRecvPacket(_ int, rlm realm, packet types.Packet)

// @ ensures rlm.PkgPath() == corePkgPath
func EmitAcknowledgePacket(_ int, rlm realm, packet types.Packet)

// @ ensures rlm.PkgPath() == corePkgPath
func EmitTimeoutPacket(_ int, rlm realm, packet types.Packet)

// @ ensures rlm.PkgPath() == corePkgPath
func EmitWriteAck(_ int, rlm realm, packet types.Packet, ack types.Acknowledgement)
