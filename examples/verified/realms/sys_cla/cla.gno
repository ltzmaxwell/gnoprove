// PKGPATH: gno.land/r/sys/cla
// Annotated excerpt of the production gno.land/r/sys/cla realm (GNO_COMMIT 7c0d7e340)
// using gnoprove's frozen canonical syntax.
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
	requiredHash string // SHA256 hash of the CLA document; empty = enforcement disabled
	claURL       string // URL where the CLA document can be found
	signatures   addrset.Set
)

// Sign records a CLA signature for the caller.
// The hash must match the current required hash.
//@ ensures hash == requiredHash
//@ ensures amember(signatures, callerOf(cur))
//@ ensures forall a address :: {amember(signatures, a)} a != callerOf(cur) ==> amember(signatures, a) == old(amember(signatures, a))
//@ ensures unchanged(requiredHash)
func Sign(cur realm, hash string) {
	if hash != requiredHash {
		panic("hash does not match required CLA hash")
	}

	caller := cur.Previous().Address()
	signatures.Add(caller)

	chain.Emit(
		SignedEvent,
		"signer", caller.String(),
		"hash", hash,
	)
}

// HasValidSignature checks if an address has signed the current required CLA.
// Returns true if CLA enforcement is disabled (requiredHash == ""),
// or if the address has signed.
//@ ensures result == (requiredHash == "" || amember(signatures, addr))
func HasValidSignature(addr address) bool {
	if requiredHash == "" {
		return true
	}
	return signatures.Has(addr)
}
