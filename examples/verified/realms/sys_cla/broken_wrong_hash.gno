// PKGPATH: gno.land/r/sys/cla
package cla

import (
	"chain"

	"gno.land/p/moul/addrset/v0"
)

//@ use "addrset/set"
//@ use "std/realm"
//@ use "std/address"

const SignedEvent = "CLASigned"

//@ invariant owns(ASet(signatures))
var (
	requiredHash string
	claURL       string
	signatures   addrset.Set
)

//@ ensures hash == requiredHash
//@ ensures amember(signatures, callerOf(cur))
func Sign(cur realm, hash string) {
	// BUG: omits hash != requiredHash check, letting callers sign arbitrary hashes!
	caller := cur.Previous().Address()
	signatures.Add(caller)

	chain.Emit(
		SignedEvent,
		"signer", caller.String(),
		"hash", hash,
	)
}
