package sugar

// The old-syntax twin of sugar.gno: corpus clauses copied verbatim with
// their functions, each under the line it came from. sugar.gno says the
// same in the readable forms; TestSugarTwins pins the two Viper outputs equal.

import (
	"errors"
	"math"
	"math/overflow"

	"gno.land/p/nt/avl/v0"
)

// @ use "avl/objects" game
// @ use "avl/ledger"
// @ use "std/overflow"

const (
	empty = iota
	rock
	paper
	scissors
	last
)

type game struct {
	player1, player2 address // shifumi is a 2 players game
	move1, move2     int     // can be empty, rock, paper, or scissors
}

var games avl.Tree

// from testdata/real/shifumi.gno:42
// @ requires has(games, keyOf(games, g)) && obj(games, keyOf(games, g)) == g
// @ requires forall k string :: {obj(games, k)} has(games, k) ==> empty <= obj(games, k).move1 && obj(games, k).move1 < last && empty <= obj(games, k).move2 && obj(games, k).move2 < last
// @ ensures  has(games, keyOf(games, g)) && obj(games, keyOf(games, g)) == g
// @ ensures  forall k string :: {obj(games, k)} has(games, k) ==> empty <= obj(games, k).move1 && obj(games, k).move1 < last && empty <= obj(games, k).move2 && obj(games, k).move2 < last
func (g *game) play(player address, move int) error {
	if !(move > empty && move < last) {
		return errors.New("invalid move")
	}
	if player != g.player1 && player != g.player2 {
		return errors.New("invalid player")
	}
	if player == g.player1 && g.move1 == empty {
		g.move1 = move
		return nil
	}
	if player == g.player2 && g.move2 == empty {
		g.move2 = move
		return nil
	}
	return errors.New("already played")
}

// An ID is a simple sequential ID generator.
type ID uint64

const maxID ID = 1<<64 - 1

// from testdata/real/seqid.gno:29
// @ requires acc(i)
// @ ensures acc(i)
// @ ensures old(*i) == maxID ==> !res1 && *i == old(*i)
// @ ensures old(*i) != maxID ==> res1 && *i == old(*i) + 1 && res0 == *i
func (i *ID) TryNext() (ID, bool) {
	if *i == maxID {
		// Addition will overflow.
		return 0, false
	}
	*i++
	return *i, true
}

var (
	ErrInvalidAddress = errors.New("invalid address")
	ErrMintOverflow   = errors.New("mint overflow")
	ErrInvalidAmount  = errors.New("invalid amount")
)

type PrivateLedger struct {
	// Total supply of the token managed by this ledger.
	totalSupply int64
	// chain.Address -> int64
	balances avl.Tree
	// owner.(chain.Address)+":"+spender.(chain.Address)) -> int64
	allowances avl.Tree
}

// from testdata/real/grc20/ledger.gno:44
// @ invariant PrivateLedger: led.totalSupply == sum(led.balances)
// @ invariant PrivateLedger: forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply

// from testdata/real/grc20/ledger.gno:56
// @ requires acc(Tree(led.balances), 1/2)
// @ ensures  acc(Tree(led.balances), 1/2)
// @ ensures  res0 == bal(led.balances, addr)
func (led PrivateLedger) balanceOf(addr address) int64 {
	balance := led.balances.Get(addr.String())
	if balance == nil {
		return 0
	}
	return balance.(int64)
}

// from testdata/real/grc20/ledger.gno:119
// @ requires acc(led.allowances, 1/4)
// @ ensures  acc(led.allowances, 1/4)
func (led *PrivateLedger) Mint(addr address, amount int64) error {
	if !addr.IsValid() {
		return ErrInvalidAddress
	}
	if amount < 0 {
		return ErrInvalidAmount
	}

	// limit amount to MaxInt64 - totalSupply
	if amount > overflow.Sub64p(math.MaxInt64, led.totalSupply) {
		return ErrMintOverflow
	}

	led.totalSupply += amount
	currentBalance := led.balanceOf(addr)
	newBalance := overflow.Add64p(currentBalance, amount)

	led.balances.Set(string(addr), newBalance)

	return nil
}

var (
	ErrNegativeAmount      = errors.New("checkpoint: negative amount")
	ErrInsufficientBalance = errors.New("checkpoint: insufficient balance")
	ErrOverflow            = errors.New("checkpoint: overflow")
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

// from examples/checkpoint_votes.gno:47
// @ requires acc(v.delegates, 1/4)
// @ ensures acc(v.delegates, 1/4)
func (v *Votes) DelegateOf(account address) address { return account }

// @ requires acc(v.delegates, 1/4) && acc(v.power, 1/4) && acc(v.total, 1/4)
// @ ensures acc(v.delegates, 1/4) && acc(v.power, 1/4) && acc(v.total, 1/4)
func (v *Votes) movePower(height int64, from address, to address, amount int64) error { return nil }

// from examples/checkpoint_votes.gno:59
// @ requires acc(v.balances, 1/4) && acc(Tree(v.balances), 1/2)
// @ ensures acc(v.balances, 1/4) && acc(Tree(v.balances), 1/2)
// @ ensures res0 == bal(v.balances, account)
func (v *Votes) Balance(account address) int64 {
	if raw := v.balances.Get(account.String()); raw != nil {
		return raw.(int64)
	}
	return 0
}

// from examples/checkpoint_votes.gno:69
// @ requires amount >= 0
// @ requires acc(v.balances, 1/4) && acc(Tree(v.balances))
// @ ensures acc(v.balances, 1/4) && acc(Tree(v.balances))
// @ ensures bal(v.balances, account) == amount
// @ ensures forall k string :: {bal(v.balances, k)} k != account ==> bal(v.balances, k) == old(bal(v.balances, k))
// @ ensures sum(v.balances) == old(sum(v.balances)) - old(bal(v.balances, account)) + amount
func (v *Votes) setBalance(account address, amount int64) {
	if amount == 0 {
		v.balances.Remove(account.String())
		return
	}
	v.balances.Set(account.String(), amount)
}

// from examples/checkpoint_votes.gno:86
// @ ensures res1 ==> res0 == a + b
func addChecked(a, b int64) (int64, bool) {
	s := a + b
	if (b > 0 && s < a) || (b < 0 && s > a) {
		return 0, false
	}
	return s, true
}

// from examples/checkpoint_votes.gno:101
// @ requires acc(v.balances, 1/2) && acc(v.delegates, 1/4) && acc(v.power, 1/4) && acc(v.total, 1/4)
// @ requires acc(Tree(v.balances))
// @ requires bal(v.balances, from) <= 9223372036854775807
// @ ensures acc(v.balances, 1/2) && acc(v.delegates, 1/4) && acc(v.power, 1/4) && acc(v.total, 1/4)
// @ ensures acc(Tree(v.balances))
// @ ensures sum(v.balances) == old(sum(v.balances))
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

// from testdata/ghost.gno:57
// @ requires forall j int :: {a[j]} 0 <= j && j < 4 ==> a[j] >= 0
// @ ensures forall j int :: {res[j]} 0 <= j && j < 4 ==> res[j] >= 0
func Bump(a [4]int) (res [4]int) {
	res = a
	return
}

// from testdata/ghost.gno:79 (element permissions as a whole-slice grant, as a
// per-element permission quantifier has no readable form; the raw line is the
// header fact the post-state needs to index under it)
// @ requires accAll(s) && 0 <= i && i < len(s)
// @ ensures accAll(s) && 0 <= i && i < len(s)
// @ raw ensures s.slice_len <= s.slice_cap
// @ ensures s[i] == v
// @ ensures len(view(s)) == len(old(view(s)))
// @ ensures forall k int :: {view(s)[k]} 0 <= k && k < len(view(s)) && k != i ==>
// @ view(s)[k] == old(view(s))[k]
func Put(s []int, i int, v int) {
	s[i] = v
}
