// The grc20 oracle: the clauses gnoprove's grc20/ledger module assumes about
// p/nt/grc20, restated as Gno assertions and run on the real VM. The ghost
// views gbal and gsupply are a shadow ledger: the net of every Mint and Burn
// that returned nil, kept beside each real one.
package grc20
