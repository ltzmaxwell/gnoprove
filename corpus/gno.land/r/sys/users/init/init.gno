// Verbatim from gno.land/r/sys/users/init but for `// @` lines: the genesis
// controller. Proved: its RegisterUser writes only at genesis, the
// ChainHeight() == 0 disjunct of r/sys/users' RegisterUser (store.gno:175).
// @ use "std/calls"
package init

import (
	"chain"
	"chain/runtime"
	_ "regexp"
	_ "strings"

	"gno.land/r/sys/users"
)

// Bootstrap registers this package as a controller in r/sys/users.
// Genesis-only via AddControllerAtGenesis's own height==0 gate.
func Bootstrap(cur realm) {
	users.AddControllerAtGenesis(cross(cur), chain.PackageAddress("gno.land/r/sys/users/init"))
}

// RegisterUser registers a new user in r/sys/users at chain genesis.
// PANICS if called after genesis (height > 0).
// @ ensures runtime.ChainHeight() == 0
func RegisterUser(cur realm, name string, addr address) {
	if runtime.ChainHeight() != 0 {
		panic("r/sys/users/init.RegisterUser: genesis-only; use a whitelisted controller post-genesis (e.g. r/sys/namereg/v0.Register)")
	}
	if err := users.RegisterUserIgnoreCanonical(cross(cur), name, addr); err != nil {
		panic(err)
	}
}
