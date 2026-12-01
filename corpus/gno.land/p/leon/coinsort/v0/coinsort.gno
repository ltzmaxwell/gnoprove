// Package coinsort provides helpers to sort a slice of banker.Coins using the
// classic sort.Sort API (without relying on sort.Slice).
//
// Usage examples:
//
//	coins := banker.GetCoins("g1....")
//
//	// Ascending by balance
//	coinsort.SortByBalance(coins)
//
//	// Custom order – largest balance first
//	coinsort.SortBy(coins, func(a, b chain.Coin) bool {
//	    return a.Amount > b.Amount // descending
//	})
//
// Note: when getting banker.Coins from the banker, it's sorted by denom by default.
// Verbatim from gno.land/p/leon/coinsort/v0 (coinsort.gno) but for `// @`
// lines: the whole package. The comparator is modelled exactly; sort.Sort and
// the caller's LessFunc are uninterpreted imports, so the resulting order is
// not modelled (a slice's ordering has no sugar to state it).
package coinsort

import (
	"chain"
	"sort"
)

type ByAmount struct{ chain.Coins }

// @ ensures result == len(b.Coins)
func (b ByAmount) Len() int           { return len(b.Coins) }
// @ requires 0 <= i && i < len(b.Coins) && 0 <= j && j < len(b.Coins)
// @ ensures b.Coins[i] == old(b.Coins[j]) && b.Coins[j] == old(b.Coins[i])
func (b ByAmount) Swap(i, j int)      { b.Coins[i], b.Coins[j] = b.Coins[j], b.Coins[i] }
// @ requires 0 <= i && i < len(b.Coins) && 0 <= j && j < len(b.Coins)
// @ ensures result == (b.Coins[i].Amount < b.Coins[j].Amount)
func (b ByAmount) Less(i, j int) bool { return b.Coins[i].Amount < b.Coins[j].Amount }

// SortByBalance sorts c in ascending order by Amount.
//
//	coinsort.SortByBalance(myCoins)
func SortByBalance(c chain.Coins) {
	sort.Sort(ByAmount{c})
}

// LessFunc defines the comparison function for SortBy. It must return true if
// 'a' should come before 'b'.

type LessFunc func(a, b chain.Coin) bool

// customSorter adapts a LessFunc to sort.Interface so we can keep using
// sort.Sort (rather than sort.Slice).

type customSorter struct {
	coins chain.Coins
	less  LessFunc
}

func (cs customSorter) Len() int      { return len(cs.coins) }
func (cs customSorter) Swap(i, j int) { cs.coins[i], cs.coins[j] = cs.coins[j], cs.coins[i] }
func (cs customSorter) Less(i, j int) bool {
	return cs.less(cs.coins[i], cs.coins[j])
}

// SortBy sorts c in place using the provided LessFunc. A nil LessFunc leaves
// c untouched.
//
// Example – descending by Amount:
//
//	coinsort.SortBy(coins, func(a, b banker.Coin) bool {
//	    return a.Amount > b.Amount
//	})
func SortBy(c chain.Coins, less LessFunc) {
	if less == nil {
		return // nothing to do; keep original order
	}
	sort.Sort(customSorter{coins: c, less: less})
}
