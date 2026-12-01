package namereg

import (
	susers "gno.land/r/sys/users"
)

var paused = false // XXX: replace with p/moul/authz

// Verbatim from gno.land/r/sys/namereg/v0 (preregister.gno, admin.gno's paused, api.gno's IsPaused) but for `// @`
// lines. Proved: the genesis seed names each namespace once, so each seeded
// name has exactly one owner; init ranges over it (a slice of an anonymous
// struct) and keeps it so. Whether r/sys/users then holds each name once is
// r/sys/users' to prove (RegisterUserIgnoreCanonical; not here).

// @ invariant ownsAll(preRegisteredUsers) && len(preRegisteredUsers) <= cap(preRegisteredUsers)
// @ invariant for each i, u in preRegisteredUsers: for each j, w in preRegisteredUsers where i < j: u.Name != w.Name

// pre-registered users
var preRegisteredUsers = []struct {
	Name    string
	Address address
}{
	// system names.
	// the goal is to make them either team/DAO-owned or ownerless.
	{"archive", "g1xlnyjrnf03ju82v0f98ruhpgnquk28knmjfe5k"}, // -> @archive
	{"demo", "g13ek2zz9qurzynzvssyc4sthwppnruhnp0gdz8n"},    // -> @demo
	{"gno", "g19602kd9tfxrfd60sgreadt9zvdyyuudcyxsz8a"},     // -> @gno
	{"gnoland", "g1g3lsfxhvaqgdv4ccemwpnms4fv6t3aq3p5z6u7"}, // -> @gnoland
	{"gnolang", "g1yjlnm3z2630gg5mryjd79907e0zx658wxs9hnd"}, // -> @gnolang
	{"gov", "g1g73v2anukg4ej7axwqpthsatzrxjsh0wk797da"},     // -> @gov
	{"nt", "g15ge0ae9077eh40erwrn2eq0xw6wupwqthpv34l"},      // -> @nt
	{"sys", "g1r929wt2qplfawe4lvqv9zuwfdcz4vxdun7qh8l"},     // -> @sys
	{"x", "g164sdpew3c2t3rvxj3kmfv7c7ujlvcw2punzzuz"},       // -> @x

	// test1 user
	{"test1", "g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5"}, // -> @test1
}

// IsPaused exposes the realm's pause flag for cross-controller
// coordination.
func IsPaused() bool {
	return paused
}

func init(cur realm) {
	// add pre-registered users via the bypass path (genesis posture).
	// Errors are intentionally discarded; the seed is curated and any
	// duplicate-address / already-deleted entries (re-init across test
	// realm reuse) just no-op.
	// @ invariant ownsAll(preRegisteredUsers) && len(preRegisteredUsers) <= cap(preRegisteredUsers)
	// @ invariant for each i, u in preRegisteredUsers: for each j, w in preRegisteredUsers where i < j: u.Name != w.Name
	for _, res := range preRegisteredUsers {
		susers.RegisterUserIgnoreCanonical(cross(cur), res.Name, res.Address)
	}
}
