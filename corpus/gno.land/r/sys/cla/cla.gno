// Verbatim from gno.land/r/sys/cla (cla.gno) but for `// @` lines.
package cla

// @ use "std/realm"
// @ use "std/address"
// @ use "addrset/set"

import (
	"chain"

	"gno.land/p/moul/addrset/v0"
)

const SignedEvent = "CLASigned"

var (
	requiredHash string // SHA256 hash of the CLA document; empty = enforcement disabled
	claURL       string // URL where the CLA document can be found
	signatures   addrset.Set
)

// Sign records a CLA signature for the caller.
// The hash must match the current required hash.
// @ requires owns(ASet(signatures))
// @ ensures  owns(ASet(signatures)) && unchanged(requiredHash)
// @ ensures  hash == requiredHash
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
// @ requires reads(ASet(signatures), wildcard)
// @ ensures  reads(ASet(signatures), wildcard)
// @ ensures  requiredHash == "" ==> result
// @ ensures  requiredHash != "" ==> result == amember(signatures, addr)
func HasValidSignature(addr address) bool {
	if requiredHash == "" {
		return true
	}
	return signatures.Has(addr)
}
