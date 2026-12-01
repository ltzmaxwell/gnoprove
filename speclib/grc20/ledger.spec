// A p/nt/grc20 ledger seen from a client: gbal and gsupply are its balances
// and total, a token's getters read them through t.ledger, and Mint and Burn
// move them. The ledger's own state stays opaque (its fields are not
// modelled), so this proves the CLIENT of grc20; the oracle (oracle/grc20)
// runs every assumed clause below on the VM.

// The ledger's own state, held whole by whoever may write it.
predicate Ledger(l *grc20.PrivateLedger)

// The balance of an address and the total supply. Definitional: no body,
// pinned by the contracts.
pure func gbal(l *grc20.PrivateLedger, a address) int
  requires acc(Ledger(l), wildcard)

pure func gsupply(l *grc20.PrivateLedger) int
  requires acc(Ledger(l), wildcard)

// Everything below is ASSUMED, not checked: it is what a proof using this
// module takes on trust about p/nt/grc20.
assume pure func (t grc20.Token) BalanceOf(a address) int64
  requires acc(Ledger(t.ledger), wildcard)
  ensures  result == gbal(t.ledger, a)

assume pure func (t grc20.Token) TotalSupply() int64
  requires acc(Ledger(t.ledger), wildcard)
  ensures  result == gsupply(t.ledger)

// A new token and its ledger are the caller's, fresh, and the ledger empty.
assume func grc20.NewToken(name string, symbol string, decimals int, id seqid.ID, rlm realm) (*grc20.Token, *grc20.PrivateLedger)
  ensures acc(Ledger(result1)) && gsupply(result1) == 0
  ensures acc(result0.id) && acc(result0.name) && acc(result0.symbol) && acc(result0.decimals)
  ensures acc(result0.ledger) && acc(result0.origRealm) && result0.ledger == result1

// Mint and Burn move one balance and the total by amount, or fail.
assume func (l *grc20.PrivateLedger) Mint(a address, amount int64) error
  requires acc(Ledger(l))
  ensures  acc(Ledger(l))
  ensures  result == nil ==> gbal(l, a) == old(gbal(l, a)) + amount && gsupply(l) == old(gsupply(l)) + amount

assume func (l *grc20.PrivateLedger) Burn(a address, amount int64) error
  requires acc(Ledger(l))
  ensures  acc(Ledger(l))
  ensures  result == nil ==> gbal(l, a) == old(gbal(l, a)) - amount && gsupply(l) == old(gsupply(l)) - amount
