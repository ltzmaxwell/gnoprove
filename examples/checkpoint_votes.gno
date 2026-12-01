// An excerpt of p/nt/checkpoint/v0, proved against the SHIPPED
// specification library and nothing else: the one `use` line below is the
// whole specification of avl.Tree this file needs. p/nt/grc20 is proved
// from the same module, in testdata/real/grc20/ledger.gno, and neither
// package retypes it.
//
// What is proved: a Transfer never creates or destroys value. The total
// over every balance is the same afterwards, on every path -- the three
// error returns included.
//
// What is excerpted: the balance side of Votes. The delegation side --
// DelegateOf and movePower -- is assumed, with contracts that hand it no
// permission over Tree(v.balances). That is what lets Viper conclude it
// leaves the balance sheet alone, rather than being told so.
package checkpoint

import (
	"errors"

	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

var (
	ErrNegativeAmount = errors.New("checkpoint: negative amount")
	ErrInsufficientBalance = errors.New("checkpoint: insufficient balance")
	ErrOverflow = errors.New("checkpoint: overflow")
)

type Entry struct {
	Height int64
	Value  int64
}

type History struct {
	entries []Entry
}

type Votes struct {
	balances  *avl.Tree // address -> int64
	delegates *avl.Tree // address -> address, absent means self
	power     *avl.Tree // delegate address -> *History
	total     *History
}

/*@
// The delegation side, assumed: this excerpt is about balances. Neither
// contract mentions Tree(v.balances), so neither can reach it.
assume func (v *Votes) DelegateOf(account address) address
  requires acc(v.delegates, 1/4)
  ensures  acc(v.delegates, 1/4)

assume func (v *Votes) movePower(height int64, from address, to address, amount int64) error
  requires acc(v.delegates, 1/4) && acc(v.power, 1/4) && acc(v.total, 1/4)
  ensures  acc(v.delegates, 1/4) && acc(v.power, 1/4) && acc(v.total, 1/4)
@*/

// @ requires reads(v.balances, 1/4) && reads(Tree(v.balances))
// @ ensures  reads(v.balances, 1/4) && reads(Tree(v.balances))
// @ ensures  result == balance(v.balances, account)
func (v *Votes) Balance(account address) int64 {
	if raw := v.balances.Get(account.String()); raw != nil {
		return raw.(int64)
	}
	return 0
}

// @ requires amount >= 0
// @ requires reads(v.balances, 1/4) && owns(Tree(v.balances))
// @ ensures  reads(v.balances, 1/4) && owns(Tree(v.balances))
// @ ensures  balance(v.balances, account) == amount
// @ ensures  for each k, b in v.balances where k != account: b == old(b)
// @ ensures  total(v.balances) == old(total(v.balances)) - old(balance(v.balances, account)) + amount
func (v *Votes) setBalance(account address, amount int64) {
	if amount == 0 {
		v.balances.Remove(account.String())
		return
	}
	v.balances.Set(account.String(), amount)
}

// Exact arithmetic in the model: Int is unbounded here, so the overflow
// test never fires. The contract only says what holds when it does not,
// which is true of the int64 version too.
// @ ensures result2 ==> result == a + b
func addChecked(a, b int64) (int64, bool) {
	s := a + b
	if (b > 0 && s < a) || (b < 0 && s > a) {
		return 0, false
	}
	return s, true
}

// Half of `v.balances`, not a quarter, and the reason is worth knowing:
// Balance and setBalance each want a quarter, so a caller holding exactly
// a quarter has none left during the call. Viper then has no frame on the
// field, assumes it may have moved, and hands back a Tree keyed on some
// other reference. Keep a share across the call and the tree stays the
// same tree.
// @ requires reads(v.balances) && reads(v.delegates, 1/4) && reads(v.power, 1/4) && reads(v.total, 1/4)
// @ requires owns(Tree(v.balances))
// @ requires balance(v.balances, from) <= MaxInt64
// @ ensures  reads(v.balances) && reads(v.delegates, 1/4) && reads(v.power, 1/4) && reads(v.total, 1/4)
// @ ensures  owns(Tree(v.balances))
// @ ensures  unchanged(total(v.balances))
func (v *Votes) Transfer(height int64, from, to address, amount int64) error {
	if amount < 0 {
		return ErrNegativeAmount
	}
	fromBalance := v.Balance(from)
	if fromBalance < amount {
		return ErrInsufficientBalance
	}
	if from == to || amount == 0 {
		return nil
	}
	toBalance, ok := addChecked(v.Balance(to), amount)
	if !ok {
		return ErrOverflow
	}
	if err := v.movePower(height, v.DelegateOf(from), v.DelegateOf(to), amount); err != nil {
		return err
	}
	v.setBalance(from, fromBalance-amount)
	v.setBalance(to, toBalance)
	return nil
}
