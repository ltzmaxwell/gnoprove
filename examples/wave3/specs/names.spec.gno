package names

// @ use "gov/proposal"
// @ use "std/address"
// @ use "std/realm"
// @ use "users/resolve"

// @ ensures !old(enabled) ==> result == true
// @ ensures old(enabled) && old(paused) ==> result == false
func IsAuthorizedAddressForNamespace(address_XXX address, namespace string) bool

// @ ensures true
func resolveCurrentName(name string) (address, bool)

// @ ensures old(callerOf(cur) == admin) && enabled
func Enable(cur realm)

// @ ensures result == enabled
func IsEnabled() bool

// @ ensures old(paused != v)
func ProposeSetPaused(cur realm, v bool) dao.ProposalRequest

// @ ensures paused == v
func setPaused(_ int, rlm realm, v bool)

// @ ensures result == paused
func IsPaused() bool

// @ ensures !isEnabled ==> result == true
// @ ensures isEnabled && isPaused ==> result == false
// @ ensures isEnabled && !isPaused && (namespace == "" || !address_XXX.IsValid()) ==> result == false
// @ ensures isEnabled && !isPaused && namespace != "" && address_XXX.IsValid() && address_XXX.String() == namespace ==> result == true
// @ ensures isEnabled && !isPaused && lookup == nil && address_XXX.String() != namespace ==> result == false
func verifier(isEnabled, isPaused bool, address_XXX address, namespace string, lookup nameLookupFn) bool

// @ ensures len(result) > 0
func Render(_ string) string
