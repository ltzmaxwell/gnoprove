// Sidecar formal specification for gno.land/r/aib/ibc/core/emit.gno
// (unmodified All in Bits IBC core anti-forgery event-emission proxy gates,
// allinbits/gno-realms@60d6e5f).
//
// Proves Tier 1 anti-spoofing proxy-realm access control across all 11 exported
// Emit* entrypoints:
//   - Every Emit* entrypoint enforces rlm.PkgPath() == corePkgPath via
//     assertProxyRealm(0, rlm), guaranteeing no foreign realm can forge IBC
//     events under gno.land/r/aib/ibc/core's package path.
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
