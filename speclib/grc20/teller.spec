// Opt-in contracts for grc20.Token metadata/RealmTeller and grc20.Teller
// transfer/approve delegation used by token registries (r/nt/grc20reg/v0).
// Every clause is restated in oracle/grc20_teller and run on the real GnoVM.

assume func (t *grc20.Token) ID() string
  requires t != nil
  ensures  len(result) >= 0

assume pure func (t *grc20.Token) GetName() string
  ensures len(result) >= 0

pure func tokenSymbol(t *grc20.Token) string
  ensures len(result) >= 0

assume pure func (t *grc20.Token) GetSymbol() string
  ensures result == tokenSymbol(t)

assume pure func (t *grc20.Token) GetDecimals() int
  ensures result >= 0

assume pure func (t *grc20.Token) TotalSupply() int64
  ensures result >= 0

assume func (t *grc20.Token) RealmTeller(a0 int, rlm realm) grc20.Teller
  requires t != nil
  ensures  result != nil

assume func (t grc20.Teller) Transfer(a0 int, rlm realm, to address, amount int64) error
  requires t != nil

assume func (t grc20.Teller) Approve(a0 int, rlm realm, spender address, amount int64) error
  requires t != nil

assume func (t grc20.Teller) TransferFrom(a0 int, rlm realm, from address, to address, amount int64) error
  requires t != nil
