package coinsort

// @ use "sort/sort"

// @ requires reads(b.Coins, 1/4)
// @ ensures  reads(b.Coins, 1/4) && result == len(b.Coins)
func (b ByAmount) Len() int

// @ requires ownsAll(b.Coins) && 0 <= i && i < len(b.Coins) && 0 <= j && j < len(b.Coins)
// @ ensures  ownsAll(b.Coins) && len(b.Coins) == old(len(b.Coins))
func (b ByAmount) Swap(i, j int)

// @ requires readsAll(b.Coins, 1/4) && 0 <= i && i < len(b.Coins) && 0 <= j && j < len(b.Coins)
// @ ensures  readsAll(b.Coins, 1/4)
func (b ByAmount) Less(i, j int) bool

// @ requires reads(c, 1/4)
// @ ensures  reads(c, 1/4)
func SortByBalance(c chain.Coins)

// @ requires reads(cs.coins, 1/4)
// @ ensures  reads(cs.coins, 1/4) && result == len(cs.coins)
func (cs customSorter) Len() int

// @ requires ownsAll(cs.coins) && 0 <= i && i < len(cs.coins) && 0 <= j && j < len(cs.coins)
// @ ensures  ownsAll(cs.coins) && len(cs.coins) == old(len(cs.coins))
func (cs customSorter) Swap(i, j int)

// @ requires readsAll(cs.coins, 1/4) && 0 <= i && i < len(cs.coins) && 0 <= j && j < len(cs.coins)
// @ ensures  true
func (cs customSorter) Less(i, j int) bool

// @ requires reads(c, 1/4)
// @ ensures  reads(c, 1/4)
func SortBy(c chain.Coins, less LessFunc)
