package banker

import (
	"chain"
	"chain/banker"
	"chain/runtime/unsafe"
	"testing"

	"gno.land/p/nt/testutils/v0"
)

// The coin sets AmountOf and OriginSend are run on: empty, one coin, two
// denoms, and none of ugnot. A denom twice panics in AmountOf; nothing is said.
var coinSets = []chain.Coins{
	{},
	{{"ugnot", 7}},
	{{"ugnot", 1000}, {"foo", 3}},
	{{"foo", 3}, {"ugnot", 5}},
	{{"foo", 9}},
}

var denoms = []string{"ugnot", "foo", "bar", ""}

// coinOf and totalOf read one cell of the ledger through a readonly banker.
func coinOf(a address, d string) int64 { return banker.NewReadonlyBanker().GetCoin(a, d) }
func totalOf(d string) int64           { return banker.NewReadonlyBanker().TotalCoin(d) }

func TestAmountOfIsAFunction(t *testing.T) {
	for _, c := range coinSets {
		for _, d := range denoms {
			// assume pure func (c chain.Coins) AmountOf(denom string) int64
			if c.AmountOf(d) != c.AmountOf(d) {
				t.Errorf("%v: AmountOf(%q) is not a function of its argument", c, d)
			}
		}
	}
}

// sentUgnot is the message's ugnot: what SetOriginSend gave it, every call.
// The origin-credit entry rule stays an assumed premise: the test runtime cannot emulate the keeper crediting the target realm before entry.
func TestOriginSend(t *testing.T) {
	for _, c := range coinSets {
		testing.SetOriginSend(c)
		want := c.AmountOf("ugnot")
		// assume pure func unsafe.OriginSend() chain.Coins
		//   ensures forall d string :: {result.AmountOf(d)} result.AmountOf(d) == originSend().AmountOf(d)
		//   ensures validCoins(result)
		if got := unsafe.OriginSend().AmountOf("ugnot"); got != want || unsafe.OriginSend().AmountOf("ugnot") != got {
			t.Errorf("%v: OriginSend().AmountOf(ugnot) = %d, the message sent %d", c, got, want)
		}
	}
}

// NewBanker carries the minting realm and the type; a readonly banker reads.
func TestNewBanker(cur realm, t *testing.T) {
	// assume func banker.NewBanker(bt banker.BankerType, rlm realm) banker.Banker
	//   requires bt != 0
	//   requires bt < 4
	//   requires bt == 1 ==> rlm.Previous().IsUserCall()
	//   ensures  canonicalBanker(result)
	//   ensures  btype(result) == bt
	//   ensures  bpkgaddr(result) == rlm.Address()
	//   ensures  bpkgpath(result) == rlm.PkgPath()
	if b := banker.NewBanker(banker.BankerTypeRealmSend, cur); b == nil {
		t.Error("NewBanker(RealmSend, cur) = nil")
	}
	// assume func banker.NewReadonlyBanker() banker.Banker
	//   ensures  canonicalBanker(result)
	//   ensures  btype(result) == 0
	if b := banker.NewReadonlyBanker(); b == nil {
		t.Error("NewReadonlyBanker() = nil")
	}
}

// Every denom from the realm to a user, to itself, and of the other denoms:
// each balance moves by (a == to ? amt.AmountOf(d) : 0) - (a == from ? amt.AmountOf(d) : 0),
// which for from == to leaves it alone, and each denom's total is conserved.
// The native banker's refusal of an invalid amt is a Go panic no Gno test
// can recover, so the validity clause is allowlisted (keeper.go:261, coin.go:255).
func TestSendCoins(cur realm, t *testing.T) {
	self := cur.Address()
	user := testutils.TestAddress("oracle")
	other := testutils.TestAddress("oracle-other")
	testing.IssueCoins(self, chain.Coins{{"foo", 1000}, {"ugnot", 1000000}})
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	denoms := []string{"ugnot", "foo", "bar"}
	for _, to := range []address{user, self} {
		for _, amt := range []chain.Coins{
			{{"foo", 2}, {"ugnot", 1}},
			{{"foo", 5}, {"ugnot", 7}},
			{{"ugnot", 4242}},
			{{"foo", 5}},
		} {
			from := self
			before := map[string]map[string]int64{
				"from":  map[string]int64{},
				"to":    map[string]int64{},
				"other": map[string]int64{},
			}
			totalBefore := map[string]int64{}
			for _, d := range denoms {
				before["from"][d] = coinOf(from, d)
				before["to"][d] = coinOf(to, d)
				before["other"][d] = coinOf(other, d)
				totalBefore[d] = totalOf(d)
			}
			// assume func (b banker.Banker) SendCoins(from address, to address, amt chain.Coins)
			//   requires acc(Bank()) && acc(amt, 1/2)
			//   requires canonicalBanker(b)
			//   requires validCoins(amt)
			//   requires btype(b) != 0
			//   requires from == bpkgaddr(b)
			//   requires forall d string :: {coinbal(from, d)} coinbal(from, d) >= amt.AmountOf(d)
			//   requires forall d string :: {amt.AmountOf(d)} btype(b) == 1 ==> originSpent(d) + amt.AmountOf(d) <= originSend().AmountOf(d)
			//   ensures  acc(Bank()) && acc(amt, 1/2)
			//   ensures  forall a address :: forall d string :: {coinbal(a, d)} coinbal(a, d) == old(coinbal(a, d)) + ite(a == to, amt.AmountOf(d), 0) - ite(a == from, amt.AmountOf(d), 0)
			//   ensures  forall d string :: {coinTotal(d)} coinTotal(d) == old(coinTotal(d))
			//   ensures  forall d string :: {originSpent(d)} btype(b) == 1 ==> originSpent(d) == old(originSpent(d)) + amt.AmountOf(d)
			if b.SendCoins(from, to, amt); len(denoms) > 0 {
				check := func(name string, addr address) {
					for _, d := range denoms {
						want := before[name][d]
						if addr == to {
							want += amt.AmountOf(d)
						}
						if addr == from {
							want -= amt.AmountOf(d)
						}
						if got := coinOf(addr, d); got != want {
							t.Errorf("SendCoins(%s, %s, %v): %s balance %q: got %d, want %d", from, to, amt, name, d, got, want)
						}
					}
				}
				check("from", from)
				check("to", to)
				check("other", other)
				for _, d := range denoms {
					if got := totalOf(d); got != totalBefore[d] {
						t.Errorf("SendCoins(%s, %s, %v): total %q: got %d, want %d", from, to, amt, d, got, totalBefore[d])
					}
				}
			}
		}
	}
}

// IssueCoin and RemoveCoin move a denom under a realm-issue banker.
func TestIssueRemoveCoin(cur realm, t *testing.T) {
	denom := "/" + cur.PkgPath() + ":mytoken"
	b := banker.NewBanker(banker.BankerTypeRealmIssue, cur)
	before := coinOf(cur.Address(), denom)
	beforeTotal := totalOf(denom)
	// assume func (b banker.Banker) IssueCoin(addr address, denom string, amount int64)
	//   requires acc(Bank())
	//   requires canonicalBanker(b)
	//   requires btype(b) == 3
	//   requires amount > 0
	//   ensures  acc(Bank())
	//   ensures  coinbal(addr, denom) == old(coinbal(addr, denom)) + amount
	//   ensures  coinTotal(denom) == old(coinTotal(denom)) + amount
	//   ensures  forall a address :: {coinbal(a, denom)} a != addr ==> coinbal(a, denom) == old(coinbal(a, denom))
	//   ensures  forall d string :: {coinTotal(d)} d != denom ==> coinTotal(d) == old(coinTotal(d))
	if b.IssueCoin(cur.Address(), denom, 5); coinOf(cur.Address(), denom) != before+5 || totalOf(denom) != beforeTotal+5 {
		t.Errorf("IssueCoin(%s): bal %d -> %d, total %d -> %d", denom, before, coinOf(cur.Address(), denom), beforeTotal, totalOf(denom))
	}
	// assume func (b banker.Banker) RemoveCoin(addr address, denom string, amount int64)
	//   requires acc(Bank())
	//   requires canonicalBanker(b)
	//   requires btype(b) == 3
	//   requires amount > 0
	//   requires coinbal(addr, denom) >= amount
	//   requires coinTotal(denom) >= amount
	//   ensures  acc(Bank())
	//   ensures  coinbal(addr, denom) == old(coinbal(addr, denom)) - amount
	//   ensures  coinTotal(denom) == old(coinTotal(denom)) - amount
	//   ensures  forall a address :: {coinbal(a, denom)} a != addr ==> coinbal(a, denom) == old(coinbal(a, denom))
	//   ensures  forall d string :: {coinTotal(d)} d != denom ==> coinTotal(d) == old(coinTotal(d))
	if b.RemoveCoin(cur.Address(), denom, 3); coinOf(cur.Address(), denom) != before+2 || totalOf(denom) != beforeTotal+2 {
		t.Errorf("RemoveCoin(%s): bal %d -> %d, total %d -> %d", denom, before+5, coinOf(cur.Address(), denom), beforeTotal+5, totalOf(denom))
	}
}

// GetCoin, GetCoins and TotalCoin are pure reads of the ledger.
func TestReads(cur realm, t *testing.T) {
	b := banker.NewReadonlyBanker()
	// assume pure func (b banker.Banker) GetCoin(addr address, denom string) int64
	//   requires acc(Bank(), wildcard)
	//   requires canonicalBanker(b)
	//   ensures  result == coinbal(addr, denom)
	if got := b.GetCoin(cur.Address(), "ugnot"); got < 0 || got != b.GetCoin(cur.Address(), "ugnot") {
		t.Errorf("GetCoin(ugnot) = %d", got)
	}
	// assume pure func (b banker.Banker) GetCoins(addr address) chain.Coins
	//   requires acc(Bank(), wildcard)
	//   requires canonicalBanker(b)
	//   ensures  (forall d string :: {result.AmountOf(d)} result.AmountOf(d) == coinbal(addr, d))
	if c := b.GetCoins(cur.Address()); c.AmountOf("ugnot") != coinOf(cur.Address(), "ugnot") ||
		c.AmountOf("foo") != coinOf(cur.Address(), "foo") || c.AmountOf("bar") != coinOf(cur.Address(), "bar") {
		t.Error("GetCoins does not read the ledger denom by denom")
	}
	// assume pure func (b banker.Banker) TotalCoin(denom string) int64
	//   requires acc(Bank(), wildcard)
	//   requires canonicalBanker(b)
	//   ensures  result == coinTotal(denom)
	if got := b.TotalCoin("ugnot"); got < 0 || got != b.TotalCoin("ugnot") {
		t.Errorf("TotalCoin(ugnot) = %d", got)
	}
}

// Under Withdraw's vault() premise: a realm's crossing frame has its
// package's address, the one RealmSend spends from.
func TestFrameIsThePackageAddress(cur realm, t *testing.T) {
	func(cur realm) {
		if cur.Address() != chain.PackageAddress(cur.PkgPath()) {
			t.Errorf("crossing frame: Address() %s, package address %s", cur.Address(), chain.PackageAddress(cur.PkgPath()))
		}
	}(cross(cur))
}

func coinbal(a address, d string) int64 { return coinOf(a, d) }
func coinTotal(d string) int64          { return totalOf(d) }

// pure func coinbal(a address, d string) int
//   ensures  result >= 0
func TestCoinbal(cur realm, t *testing.T) {
	if n := coinbal(testutils.TestAddress("nobody"), "ugnot"); n != 0 {
		t.Errorf("an unused address holds %d", n)
	}
	for _, d := range denoms[:3] {
		if n := coinbal(cur.Address(), d); n < 0 {
			t.Errorf("this realm holds %d of %q", n, d)
		}
	}
}

// pure func coinTotal(d string) int
//   ensures  result >= 0
func TestCoinTotal(cur realm, t *testing.T) {
	if n := coinTotal("ugnot"); n < coinOf(cur.Address(), "ugnot") {
		t.Errorf("the total %d is below one balance", n)
	}
	for _, d := range denoms[:3] {
		if n := coinTotal(d); n < 0 {
			t.Errorf("the total of %q is %d", d, n)
		}
	}
}

func originSend() chain.Coins { return unsafe.OriginSend() }

// pure func originSend() chain.Coins
//   ensures forall d string :: {result.AmountOf(d)} d == "ugnot" ==> result.AmountOf(d) == sentUgnot()
//   ensures forall d string :: {result.AmountOf(d)} result.AmountOf(d) >= 0
func TestOriginSendAmounts(t *testing.T) {
	testing.SetOriginSend(coinSets[2])
	if n := originSend().AmountOf("ugnot"); n != 1000 {
		t.Errorf("the message sent 1000ugnot, OriginSend says %d", n)
	}
	for _, c := range coinSets {
		testing.SetOriginSend(c)
		for _, d := range denoms {
			if n := originSend().AmountOf(d); n < 0 || n != c.AmountOf(d) {
				t.Errorf("%v: OriginSend().AmountOf(%q) = %d", c, d, n)
			}
		}
	}
}

// originSpent is what left this realm since the message began, by balance.
var spentFrom = map[string]int64{}

func originSpent(self address, d string) int64 {
	if _, begun := spentFrom[d]; !begun {
		testing.IssueCoins(self, chain.Coins{{d, 1000}})
		spentFrom[d] = coinOf(self, d)
	}
	return spentFrom[d] - coinOf(self, d)
}

// pure func originSpent(d string) int
//   ensures  result >= 0
func TestOriginSpent(cur realm, t *testing.T) {
	if n := originSpent(cur.Address(), "ugnot"); n != 0 {
		t.Errorf("%d spent before any send", n)
	}
	self, user := cur.Address(), testutils.TestAddress("oracle")
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	for i := int64(1); i <= 3; i++ {
		b.SendCoins(self, user, chain.Coins{{"ugnot", 7}})
		if n := originSpent(self, "ugnot"); n != 7*i {
			t.Errorf("%d spent after %d sends of 7", n, i)
		}
	}
}
