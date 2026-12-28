// The chain banker as a client realm sees it, from
// gnovm/stdlibs/chain/banker/banker.gno. The bank's state stays opaque:
// `Bank()` is held whole by whoever may write it, and `coinbal`/`coinTotal`
// read one address's balance and the total under one denom. Every assumed
// clause is restated in oracle/banker and run.
//
// `coinbal` is the ledger the brief calls `coinbal(addr, denom)` -- never
// `bal`, which avl/ledger already defines. The total is `coinTotal(denom)`
// rather than `total` for the same reason: `total` is an existing ghost
// sugar word for `sum`.

use "std/realm"

// The two denom rules of banker.gno, stated as uninterpreted functions with
// the facts the proofs see as axioms: a recursive definition here would need
// a termination measure Viper can no longer check. IssueCoin/RemoveCoin mint
// only the realm's own denom "/" ++ pkgPath ++ ":" ++ base; GetCoin/TotalCoin
// accept the native "ugnot" or a denom of that shape (the filetest panics on
// UPPERCASE). The domain below pins the concrete denoms the fixtures and the
// corpus filetests use.
domain BankDenom {
  function validDenom(denom: Seq[Int]): Bool
  function validBaseDenom(base: Seq[Int]): Bool
  function validIssueDenom(path: Seq[Int], denom: Seq[Int]): Bool

  // "ugnot" is always a valid read denom; "UPPERCASE" is not.
  axiom validDenomUgnot {
    validDenom(Seq(117, 103, 110, 111, 116))
  }
  axiom validDenomUppercase {
    !validDenom(Seq(85, 80, 80, 69, 82, 67, 65, 83, 69))
  }

  // The chain's assertCoinDenom: a realm's own denom is "/" ++ pkgPath ++ ":"
  // ++ a valid base.
  axiom validIssueDenomPrefixed {
    forall p: Seq[Int], base: Seq[Int] :: { validIssueDenom(p, Seq(47) ++ p ++ Seq(58) ++ base) }
      validBaseDenom(base) ==> validIssueDenom(p, Seq(47) ++ p ++ Seq(58) ++ base)
  }

  // A realm's own denom "/" ++ path ++ ":mytoken" is a valid issue denom;
  // a bare "mytoken" (no slash, no path) is not.
  axiom validIssueDenomOwn {
    forall path: Seq[Int] :: { validIssueDenom(path, Seq(47) ++ path ++ Seq(58, 109, 121, 116, 111, 107, 101, 110)) }
      validIssueDenom(path, Seq(47) ++ path ++ Seq(58, 109, 121, 116, 111, 107, 101, 110))
  }
  axiom validIssueDenomBare {
    forall path: Seq[Int] :: { validIssueDenom(path, Seq(109, 121, 116, 111, 107, 101, 110)) }
      !validIssueDenom(path, Seq(109, 121, 116, 111, 107, 101, 110))
  }
}

// The bank's state, never looked inside.
predicate Bank()

// One address's balance under one denom, and the chain's total of a denom.
// Definitional, pinned by the contracts.
pure func coinbal(a address, d string) int
  requires acc(Bank(), wildcard)
  ensures  result >= 0
  decreases

pure func coinTotal(d string) int
  requires acc(Bank(), wildcard)
  ensures  result >= 0
  decreases

// The ugnot an address holds, kept for the older proofs over chain/banker.
// It is the native denom's cell of the ledger, so the pre-T124 contracts
// over ugnot and the new SendCoins/IssueCoin/RemoveCoin clauses over coinbal
// name the same balance.
pure func ugnot(a address) int
  requires acc(Bank(), wildcard)
  ensures  result >= 0
  decreases
{ coinbal(a, "ugnot") }

// The ugnot the current message sent: one value for the whole message.
pure func sentUgnot() int
  decreases

// Everything below is ASSUMED, not checked.
assume pure func (c chain.Coins) AmountOf(denom string) int64

// The keeper's IsValid (tm2/pkg/std/coin.go:255): valid denoms, positive
// amounts, strictly ascending.
pure func validCoins(c chain.Coins) bool

// The transaction's carried coins, as a frame relation. Nullary is the
// cheapest form: the frame model needs no root(top) to name the same value
// in caller and callee; MsgCall.ValidateBasic makes the carried coins valid.
pure func originSend() chain.Coins
  ensures forall d string :: {result.AmountOf(d)} d == "ugnot" ==> result.AmountOf(d) == sentUgnot()
  ensures forall d string :: {result.AmountOf(d)} result.AmountOf(d) >= 0
  ensures validCoins(result)

// The coins an origin-send banker has already moved in this transaction,
// per denom. Crossing entries inhale originSpent(d) == 0 on user calls, and
// SendCoins advances it under Bank().
pure func originSpent(d string) int
  requires acc(Bank(), wildcard)
  ensures  result >= 0
  decreases

assume pure func unsafe.OriginSend() chain.Coins
  ensures forall d string :: {result.AmountOf(d)} result.AmountOf(d) == originSend().AmountOf(d)
  ensures validCoins(result)

// The banker's own fields, as far as a caller may name them: its type,
// whether it is a canonical VM banker (returned by NewBanker or
// NewReadonlyBanker, not an arbitrary user type implementing banker.Banker),
// and the realm that minted it (whose address is the only from SendCoins takes).
pure func canonicalBanker(b banker.Banker) bool
assume pure func btype(b *banker.Banker) int
assume pure func bpkgaddr(b *banker.Banker) address
assume pure func bpkgpath(b *banker.Banker) string

// NewBanker: Readonly (0) is refused, the type must be in range, an origin
// send needs a user-call previous realm, and the result carries the type
// and the realm that minted it. frameOf(rlm) == top and sub-realm gating are
// checked by the body translator, not here: they need the frame model.
assume func banker.NewBanker(bt banker.BankerType, rlm realm) *banker.Banker
  requires bt != 0
  requires bt < 4
  requires bt == 1 ==> rlm.Previous().IsUserCall()
  ensures  canonicalBanker(result)
  ensures  btype(result) == bt
  ensures  bpkgaddr(result) == rlm.Address()
  ensures  bpkgpath(result) == rlm.PkgPath()

assume func banker.NewReadonlyBanker() *banker.Banker
  ensures  canonicalBanker(result)
  ensures  btype(result) == 0

// Every denom in `amt` moves at once: from loses amt.AmountOf(d), to gains
// it (for from == to a balance is left alone), every other (address, denom)
// is untouched, and each denom's total is conserved. The keeper refuses an
// invalid amt before moving anything (AddCoins/SubtractCoins), so amt must
// be valid: every denom valid, every amount positive, denoms strictly
// ascending. An origin-send banker is additionally bounded by the
// transaction's carried coins, and its spent ghost advances by amt.
assume func (b banker.Banker) SendCoins(from address, to address, amt chain.Coins)
  requires acc(Bank()) && acc(amt, 1/2)
  requires canonicalBanker(b)
  requires validCoins(amt)
  requires btype(b) != 0
  requires from == bpkgaddr(b)
  requires forall d string :: {coinbal(from, d)} coinbal(from, d) >= amt.AmountOf(d)
  requires forall d string :: {amt.AmountOf(d)} btype(b) == 1 ==> originSpent(d) + amt.AmountOf(d) <= originSend().AmountOf(d)
  ensures  acc(Bank()) && acc(amt, 1/2)
  ensures  forall a address :: forall d string :: {coinbal(a, d)} coinbal(a, d) == old(coinbal(a, d)) + ite(a == to, amt.AmountOf(d), 0) - ite(a == from, amt.AmountOf(d), 0)
  ensures  forall d string :: {coinTotal(d)} coinTotal(d) == old(coinTotal(d))
  ensures  forall d string :: {originSpent(d)} btype(b) == 1 ==> originSpent(d) == old(originSpent(d)) + amt.AmountOf(d)

// Minting and burning one denom, only for the realm-issue banker. The
// keeper's AddCoins/SubtractCoins (keeper.go:261,303) validate the single
// coin, so amount must be positive and RemoveCoin requires sufficient balance.
assume func (b banker.Banker) IssueCoin(addr address, denom string, amount int64)
  requires acc(Bank())
  requires canonicalBanker(b)
  requires btype(b) == 3
  requires amount > 0
  ensures  acc(Bank())
  ensures  coinbal(addr, denom) == old(coinbal(addr, denom)) + amount
  ensures  coinTotal(denom) == old(coinTotal(denom)) + amount
  ensures  forall a address :: {coinbal(a, denom)} a != addr ==> coinbal(a, denom) == old(coinbal(a, denom))
  ensures  forall d string :: {coinTotal(d)} d != denom ==> coinTotal(d) == old(coinTotal(d))

assume func (b banker.Banker) RemoveCoin(addr address, denom string, amount int64)
  requires acc(Bank())
  requires canonicalBanker(b)
  requires btype(b) == 3
  requires amount > 0
  requires coinbal(addr, denom) >= amount
  requires coinTotal(denom) >= amount
  ensures  acc(Bank())
  ensures  coinbal(addr, denom) == old(coinbal(addr, denom)) - amount
  ensures  coinTotal(denom) == old(coinTotal(denom)) - amount
  ensures  forall a address :: {coinbal(a, denom)} a != addr ==> coinbal(a, denom) == old(coinbal(a, denom))
  ensures  forall d string :: {coinTotal(d)} d != denom ==> coinTotal(d) == old(coinTotal(d))

// The reads: a balance, every balance, and the total. A user type may
// implement banker.Banker and answer anything, so they ask for a real one.
assume pure func (b banker.Banker) GetCoin(addr address, denom string) int64
  requires acc(Bank(), wildcard)
  requires canonicalBanker(b)
  ensures  result == coinbal(addr, denom)

assume pure func (b banker.Banker) GetCoins(addr address) chain.Coins
  requires acc(Bank(), wildcard)
  requires canonicalBanker(b)
  ensures  (forall d string :: {result.AmountOf(d)} result.AmountOf(d) == coinbal(addr, d))

assume pure func (b banker.Banker) TotalCoin(denom string) int64
  requires acc(Bank(), wildcard)
  requires canonicalBanker(b)
  ensures  result == coinTotal(denom)
