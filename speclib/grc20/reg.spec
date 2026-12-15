// Contracts for gno.land/r/nt/grc20reg/v0.Register and read-only Token/Ledger
// helpers used by GRC20 realms (wugnot, foo20, etc.).
assume func grc20reg.Register(cur realm, token *grc20.Token, slug string) string
  requires token != nil
  requires acc(token.id, wildcard) && acc(token.name, wildcard) && acc(token.symbol, wildcard)
  requires acc(token.decimals, wildcard) && acc(token.ledger, wildcard) && acc(token.origRealm, wildcard)

assume pure func (t grc20.Token) Allowance(owner address, spender address) int64
  requires acc(Ledger(t.ledger), wildcard)
  ensures  result >= 0

assume pure func (t grc20.Token) RenderHome() string
  requires acc(Ledger(t.ledger), wildcard)
  ensures  len(result) >= 0

// knownTeller marks grc20.Teller implementations minted by grc20.PrivateLedger,
// distinguishing them from arbitrary user types implementing the open Teller
// interface (whose BalanceOf/TotalSupply/Allowance may return negative values).
pure func knownTeller(t grc20.Teller) bool

assume func (l *grc20.PrivateLedger) CallerTeller() grc20.Teller
  ensures result != nil && knownTeller(result)

assume func (t grc20.Teller) TotalSupply() int64
  requires t != nil
  ensures  knownTeller(t) ==> result >= 0

assume func (t grc20.Teller) BalanceOf(owner address) int64
  requires t != nil
  ensures  knownTeller(t) ==> result >= 0

assume func (t grc20.Teller) Allowance(owner address, spender address) int64
  requires t != nil
  ensures  knownTeller(t) ==> result >= 0
