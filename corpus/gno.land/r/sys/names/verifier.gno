package names

// @ use "std/realm"
// @ use "std/address"

import (
	"chain"

	susers "gno.land/r/sys/users"
)

// Verbatim from gno.land/r/sys/names (verifier.gno) but for `// @` lines.
// Proved: the admin is fixed; only the admin enables enforcement; once on
// and unpaused, an address (PA) namespace is open to exactly the address it
// names when no name lookup is given, and to it always. Left out:
// ProposeSetPaused, whose executor literal writes paused (an escaping literal
// gets no write share here); setPaused, which that literal calls, is in.

// @ invariant admin == "g1skl80cuz8zq3lul9pgz5pc35l2pfzgxgfpsqkx"

var (
	admin   = address("g1skl80cuz8zq3lul9pgz5pc35l2pfzgxgfpsqkx")
	enabled = false
	paused  = false
)

// nameLookupFn returns (addr, ok) for a given registered name. Allows
// the verifier function to be unit-tested without wiring up r/sys/users
// state — production binds resolveCurrentName as the lookup, tests pass
// nil (PA-only) or a fake.
type nameLookupFn func(name string) (addr address, ok bool)

// @ ensures !enabled ==> result
// @ ensures enabled && paused ==> !result
// @ ensures enabled && result ==> namespace != "" && address_XXX.IsValid()
func IsAuthorizedAddressForNamespace(address_XXX address, namespace string) bool {
	return verifier(enabled, paused, address_XXX, namespace, resolveCurrentName)
}

/*@
assume func susers.ResolveName(name string) (*users.UserData, bool)
  ensures result0 != nil ==> reads(result0.addr, wildcard) && reads(result0.username, wildcard) && reads(result0.deleted, wildcard)
@*/

func resolveCurrentName(name string) (address, bool) {
	data, isCurrent := susers.ResolveName(name)
	if data == nil || !isCurrent {
		return "", false
	}
	return data.Addr(), true
}

// Only the admin switches enforcement on.
// @ ensures callerOf(cur) == admin && enabled && unchanged(paused)
func Enable(cur realm) {
	if !cur.IsCurrent() {
		panic("unauthorized: cur is not the caller's live realm")
	}
	if cur.Previous().Address() != admin {
		panic("caller is not admin")
	}
	enabled = true
}

// @ ensures result == enabled
func IsEnabled() bool {
	return enabled
}

// setPaused is the private actuator behind ProposeSetPaused's executor
// callback. It is unexported to ensure no path outside the proposal
// flow can flip the flag — every state change goes through GovDAO.
//
// Emits NamespaceEnforcement{Paused,Unpaused} with the executor's
// realm path for off-chain audit trails.
// @ ensures paused == v && unchanged(enabled)
func setPaused(_ int, rlm realm, v bool) {
	paused = v
	if v {
		chain.Emit("NamespaceEnforcementPaused", "by", rlm.Previous().PkgPath())
	} else {
		chain.Emit("NamespaceEnforcementUnpaused", "by", rlm.Previous().PkgPath())
	}
}

// @ ensures result == paused
func IsPaused() bool {
	return paused
}

// A PA namespace belongs to the address it names: open to it always, and
// with no lookup to it alone.
// @ ensures !isEnabled ==> result
// @ ensures isEnabled && isPaused ==> !result
// @ ensures isEnabled && result ==> namespace != "" && address_XXX.IsValid()
// @ ensures isEnabled && !isPaused && namespace != "" && address_XXX.IsValid() && address_XXX.String() == namespace ==> result
// @ ensures isEnabled && result && lookup == nil ==> address_XXX.String() == namespace
func verifier(isEnabled, isPaused bool, address_XXX address, namespace string, lookup nameLookupFn) bool {
	if !isEnabled {
		return true // pre-genesis / dev convenience: bypass everything
	}

	if isPaused {
		return false // emergency halt: reject every deploy including PA
	}

	if namespace == "" || !address_XXX.IsValid() {
		return false
	}

	// Path 1: PA (personal-address) namespace.
	// gno.land/{p,r}/{ADDRESS}/**
	if address_XXX.String() == namespace {
		return true
	}

	// Path 2: registered-name namespace via r/sys/users.
	if lookup != nil {
		if owner, ok := lookup(namespace); ok && owner == address_XXX {
			return true
		}
	}

	return false
}
