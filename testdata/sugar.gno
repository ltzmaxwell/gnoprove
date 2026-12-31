package sugar

// The readable twin of sugar_old.gno: the same corpus functions, every
// clause in the readable forms. TestSugarTwins pins the two Viper outputs
// equal, so each form desugars to exactly the clause it replaces.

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
// @ requires held(games, keyOf(games, g)) && object(games, keyOf(games, g)) == g
// @ requires for each o in games: empty <= o.move1 && o.move1 < last && empty <= o.move2 && o.move2 < last
// @ ensures  held(games, keyOf(games, g)) && object(games, keyOf(games, g)) == g
// @ ensures  for each o in games: empty <= o.move1 && o.move1 < last && empty <= o.move2 && o.move2 < last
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
// @ requires owns(i)
// @ ensures owns(i)
// @ ensures old(*i) == maxID ==> !result2 && unchanged(*i)
// @ ensures old(*i) != maxID ==> result2 && *i == old(*i) + 1 && result == *i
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
	// The total of the token managed by this ledger.
	totalSupply int64
	// chain.Address -> int64
	balances avl.Tree
	// owner.(chain.Address)+":"+spender.(chain.Address)) -> int64
	allowances avl.Tree
}

// from testdata/real/grc20/ledger.gno:44
// @ invariant PrivateLedger: led.totalSupply == total(led.balances)
// @ invariant PrivateLedger: for each b in led.balances: b <= led.totalSupply

// from testdata/real/grc20/ledger.gno:56
// @ requires reads(Tree(led.balances))
// @ ensures  reads(Tree(led.balances))
// @ ensures  result == balance(led.balances, addr)
func (led PrivateLedger) balanceOf(addr address) int64 {
	balance := led.balances.Get(addr.String())
	if balance == nil {
		return 0
	}
	return balance.(int64)
}

// from testdata/real/grc20/ledger.gno:119
// @ requires reads(led.allowances, 1/4)
// @ ensures  reads(led.allowances, 1/4)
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
// @ requires reads(v.delegates, 1/4)
// @ ensures reads(v.delegates, 1/4)
func (v *Votes) DelegateOf(account address) address { return account }

// @ requires reads(v.delegates, 1/4) && reads(v.power, 1/4) && reads(v.total, 1/4)
// @ ensures reads(v.delegates, 1/4) && reads(v.power, 1/4) && reads(v.total, 1/4)
func (v *Votes) movePower(height int64, from address, to address, amount int64) error { return nil }

// from examples/checkpoint_votes.gno:59
// @ requires reads(v.balances, 1/4) && reads(Tree(v.balances))
// @ ensures reads(v.balances, 1/4) && reads(Tree(v.balances))
// @ ensures result == balance(v.balances, account)
func (v *Votes) Balance(account address) int64 {
	if raw := v.balances.Get(account.String()); raw != nil {
		return raw.(int64)
	}
	return 0
}

// from examples/checkpoint_votes.gno:69
// @ requires amount >= 0
// @ requires reads(v.balances, 1/4) && owns(Tree(v.balances))
// @ ensures reads(v.balances, 1/4) && owns(Tree(v.balances))
// @ ensures balance(v.balances, account) == amount
// @ ensures for each k, b in v.balances where k != account: b == old(b)
// @ ensures total(v.balances) == old(total(v.balances)) - old(balance(v.balances, account)) + amount
func (v *Votes) setBalance(account address, amount int64) {
	if amount == 0 {
		v.balances.Remove(account.String())
		return
	}
	v.balances.Set(account.String(), amount)
}

// from examples/checkpoint_votes.gno:86
// @ ensures result2 ==> result == a + b
func addChecked(a, b int64) (int64, bool) {
	s := a + b
	if (b > 0 && s < a) || (b < 0 && s > a) {
		return 0, false
	}
	return s, true
}

// from examples/checkpoint_votes.gno:101
// @ requires reads(v.balances) && reads(v.delegates, 1/4) && reads(v.power, 1/4) && reads(v.total, 1/4)
// @ requires owns(Tree(v.balances))
// @ requires balance(v.balances, from) <= MaxInt64
// @ ensures reads(v.balances) && reads(v.delegates, 1/4) && reads(v.power, 1/4) && reads(v.total, 1/4)
// @ ensures owns(Tree(v.balances))
// @ ensures total(v.balances) == old(total(v.balances))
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
// @ requires for each j, x in a: x >= 0
// @ ensures for each j, x in res: x >= 0
func Bump(a [4]int) (res [4]int) {
	res = a
	return
}

// from testdata/ghost.gno:79 (element permissions as a whole-slice grant, as a
// per-element permission quantifier has no readable form; the raw line is the
// header fact the post-state needs to index under it)
// @ requires ownsAll(s) && 0 <= i && i < len(s)
// @ ensures ownsAll(s) && 0 <= i && i < len(s)
// @ raw ensures s.slice_len <= s.slice_cap
// @ ensures s[i] == v
// @ ensures len(view(s)) == len(old(view(s)))
// @ ensures for each k, x in s where k != i:
// @ x == old(x)
func Put(s []int, i int, v int) {
	s[i] = v
}
