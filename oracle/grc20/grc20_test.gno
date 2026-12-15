package grc20

import (
	"math"
	"testing"

	"gno.land/p/nt/grc20/v0"
	"gno.land/p/nt/testutils/v0"
)

// The sample addresses, the last one invalid (Mint and Burn refuse it).
var addrs = []address{testutils.TestAddress("alice"), testutils.TestAddress("bob"), address("")}

var amounts = []int64{0, 1, 7, 1000, -1, math.MaxInt64}

// sample is a real token, its ledger, and the shadow ledger the model reads:
// gbal(l, a) is bal[a] and gsupply(l) is sum.
type sample struct {
	tok *grc20.Token
	led *grc20.PrivateLedger
	bal map[address]int64
	sum int64
}

func (s *sample) mint(a address, amount int64) error {
	err := s.led.Mint(a, amount)
	if err == nil {
		s.bal[a] += amount
		s.sum += amount
	}
	return err
}

func (s *sample) burn(a address, amount int64) error {
	err := s.led.Burn(a, amount)
	if err == nil {
		s.bal[a] -= amount
		s.sum -= amount
	}
	return err
}

// newToken crosses once so NewToken sees a current code realm.
func newToken(cur realm) (tok *grc20.Token, led *grc20.PrivateLedger) {
	func(cur realm) {
		tok, led = grc20.NewToken("Oracle", "ORC", 0, 0, cur)
	}(cross(cur))
	return
}

// samples builds the pre-states afresh: empty, one holder, two holders, a
// holder burnt back to zero, and a supply one short of MaxInt64.
func samples(cur realm) []*sample {
	var out []*sample
	for _, mints := range [][]int64{{}, {5}, {1, 2}, {3, -3}, {math.MaxInt64 - 1}} {
		tok, led := newToken(cur)
		s := &sample{tok: tok, led: led, bal: map[address]int64{}}
		for i, m := range mints {
			a := addrs[i%2]
			if m < 0 {
				s.burn(addrs[(i-1)%2], -m)
			} else {
				s.mint(a, m)
			}
		}
		out = append(out, s)
	}
	return out
}

// TestBalanceOfReadsTheLedger: every balance is the shadow's, on each
// sample and after each Mint and Burn of a sample amount.
func TestBalanceOfReadsTheLedger(cur realm, t *testing.T) {
	check := func(s *sample, what string) {
		for _, a := range addrs {
			// assume pure func (t grc20.Token) BalanceOf(a address) int64
			//   requires acc(Ledger(t.ledger), wildcard)
			//   ensures  result == gbal(t.ledger, a)
			if got := s.tok.BalanceOf(a); got != s.bal[a] || s.tok.BalanceOf(a) != got || s.tok.TotalSupply() != s.sum {
				t.Errorf("%s: BalanceOf(%q) = %d, model %d", what, a, got, s.bal[a])
			}
		}
	}
	for _, s := range samples(cur) {
		check(s, "sample")
		for _, a := range addrs {
			for _, v := range amounts {
				s.mint(a, v)
				check(s, "after Mint")
				s.burn(a, v)
				check(s, "after Burn")
			}
		}
	}
}

// TestTotalSupplyReadsTheLedger: the total is the shadow's, likewise.
func TestTotalSupplyReadsTheLedger(cur realm, t *testing.T) {
	check := func(s *sample, what string) {
		// assume pure func (t grc20.Token) TotalSupply() int64
		//   requires acc(Ledger(t.ledger), wildcard)
		//   ensures  result == gsupply(t.ledger)
		if got := s.tok.TotalSupply(); got != s.sum || s.tok.TotalSupply() != got {
			t.Errorf("%s: TotalSupply() = %d, model %d", what, got, s.sum)
		}
	}
	for _, s := range samples(cur) {
		check(s, "sample")
		for _, a := range addrs {
			for _, v := range amounts {
				s.mint(a, v)
				check(s, "after Mint")
				s.burn(a, v)
				check(s, "after Burn")
			}
		}
	}
}

// moved: on success, a's balance and the total moved by delta, read through
// the getters the two tests above pin to the shadow.
func moved(s *sample, a address, err error, oldBal, oldSum, delta int64) bool {
	return err != nil || (s.tok.BalanceOf(a) == oldBal+delta && s.tok.TotalSupply() == oldSum+delta)
}

func TestMintMovesBalanceAndSupply(cur realm, t *testing.T) {
	for _, a := range addrs {
		for _, v := range amounts {
			for _, s := range samples(cur) {
				oldBal, oldSum := s.tok.BalanceOf(a), s.tok.TotalSupply()
				// assume func (l *grc20.PrivateLedger) Mint(a address, amount int64) error
				//   requires acc(Ledger(l))
				//   ensures  acc(Ledger(l))
				//   ensures  result == nil ==> gbal(l, a) == old(gbal(l, a)) + amount && gsupply(l) == old(gsupply(l)) + amount
				if err := s.led.Mint(a, v); !moved(s, a, err, oldBal, oldSum, v) {
					t.Errorf("Mint(%q, %d): bal %d (was %d), supply %d (was %d)", a, v, s.tok.BalanceOf(a), oldBal, s.tok.TotalSupply(), oldSum)
				}
			}
		}
	}
}

func TestBurnMovesBalanceAndSupply(cur realm, t *testing.T) {
	for _, a := range addrs {
		for _, v := range amounts {
			for _, s := range samples(cur) {
				oldBal, oldSum := s.tok.BalanceOf(a), s.tok.TotalSupply()
				// assume func (l *grc20.PrivateLedger) Burn(a address, amount int64) error
				//   requires acc(Ledger(l))
				//   ensures  acc(Ledger(l))
				//   ensures  result == nil ==> gbal(l, a) == old(gbal(l, a)) - amount && gsupply(l) == old(gsupply(l)) - amount
				if err := s.led.Burn(a, v); !moved(s, a, err, oldBal, oldSum, -v) {
					t.Errorf("Burn(%q, %d): bal %d (was %d), supply %d (was %d)", a, v, s.tok.BalanceOf(a), oldBal, s.tok.TotalSupply(), oldSum)
				}
			}
		}
	}
}

// The clauses must not be vacuous: every success path is taken somewhere.
func TestMintAndBurnSucceedOnTheSamples(cur realm, t *testing.T) {
	s := samples(cur)[2]
	if s.mint(addrs[0], 7) != nil || s.burn(addrs[1], 2) != nil || s.burn(addrs[0], 8) != nil {
		t.Error("a valid Mint or Burn failed")
	}
	if s.mint(addrs[2], 1) == nil || s.burn(addrs[0], 1) == nil {
		t.Error("an invalid Mint or Burn succeeded")
	}
}

// tokName and tokSymbol of speclib/grc20/token.spec are GetName and
// GetSymbol: what NewToken was given, read twice alike.
func TestNewTokenNameSymbol(cur realm, t *testing.T) {
	for _, c := range []struct{ name, symbol string }{{"Oracle", "ORC"}, {"wrapped GNOT", "wugnot"}, {"x", "a_b-9"}} {
		func(cur realm) {
			// assume func grc20.NewToken(name string, symbol string, decimals int, id seqid.ID, rlm realm) (*grc20.Token, *grc20.PrivateLedger)
			//   ensures result0 != nil && tokName(result0) == name && tokSymbol(result0) == symbol
			//   ensures acc(result0.id, wildcard) && acc(result0.name, wildcard) && acc(result0.symbol, wildcard)
			//   ensures acc(result0.decimals, wildcard) && acc(result0.ledger, wildcard) && acc(result0.origRealm, wildcard)
			if tok, _ := grc20.NewToken(c.name, c.symbol, 0, 0, cur); tok == nil || tok.GetName() != c.name || tok.GetSymbol() != c.symbol || tok.GetSymbol() != tok.GetSymbol() {
				t.Errorf("NewToken(%q, %q): token %v", c.name, c.symbol, tok)
			}
		}(cross(cur))
	}
}

// A new token's ledger is empty: gsupply(l) is what TotalSupply reads.
func TestNewTokenEmpty(cur realm, t *testing.T) {
	for _, c := range []struct{ name, symbol string }{{"Oracle", "ORC"}, {"wrapped GNOT", "wugnot"}} {
		func(cur realm) {
			// assume func grc20.NewToken(name string, symbol string, decimals int, id seqid.ID, rlm realm) (*grc20.Token, *grc20.PrivateLedger)
			//   ensures acc(Ledger(result1)) && gsupply(result1) == 0
			//   ensures acc(result0.id) && acc(result0.name) && acc(result0.symbol) && acc(result0.decimals)
			//   ensures acc(result0.ledger) && acc(result0.origRealm) && result0.ledger == result1
			if tok, led := grc20.NewToken(c.name, c.symbol, 0, 0, cur); led == nil || tok.TotalSupply() != 0 || !emptyLedger(tok) || !ledgerOf(tok, led) {
				t.Errorf("NewToken(%q): ledger %v, supply %d", c.name, led, tok.TotalSupply())
			}
		}(cross(cur))
	}
}

// emptyLedger: no sample address holds any of tok.
func emptyLedger(tok *grc20.Token) bool {
	for _, a := range addrs {
		if tok.BalanceOf(a) != 0 {
			return false
		}
	}
	return true
}


// ledgerOf: led is tok's ledger -- a mint through led is what tok reads.
func ledgerOf(tok *grc20.Token, led *grc20.PrivateLedger) bool {
	before := tok.BalanceOf(addrs[0])
	if led.Mint(addrs[0], 1) != nil {
		return false
	}
	return tok.BalanceOf(addrs[0]) == before+1 && tok.TotalSupply() == 1
}

func TestTokenAndTellerReadClauses(cur realm, t *testing.T) {
	func(cur realm) {
		tok, led := grc20.NewToken("Oracle", "ORC", 0, 0, cur)
		_ = led.Mint(addrs[0], 10)
		// assume pure func (t grc20.Token) Allowance(owner address, spender address) int64
		//   requires acc(Ledger(t.ledger), wildcard)
		//   ensures  result >= 0
		if got := tok.Allowance(addrs[0], addrs[1]); got < 0 || got != tok.Allowance(addrs[0], addrs[1]) {
			t.Errorf("Token.Allowance = %d", got)
		}
		// assume pure func (t grc20.Token) RenderHome() string
		//   requires acc(Ledger(t.ledger), wildcard)
		//   ensures  len(result) >= 0
		if got := tok.RenderHome(); len(got) < 0 || got != tok.RenderHome() {
			t.Errorf("Token.RenderHome not pure")
		}
		var tel grc20.Teller
		// assume func (l *grc20.PrivateLedger) CallerTeller() grc20.Teller
		//   ensures result != nil && knownTeller(result)
		if tel = led.CallerTeller(); tel == nil {
			t.Fatal("CallerTeller returned nil")
		}
		// assume func (t grc20.Teller) TotalSupply() int64
		//   requires t != nil
		//   ensures  knownTeller(t) ==> result >= 0
		if got := tel.TotalSupply(); got < 0 {
			t.Errorf("Teller.TotalSupply = %d", got)
		}
		// assume func (t grc20.Teller) BalanceOf(owner address) int64
		//   requires t != nil
		//   ensures  knownTeller(t) ==> result >= 0
		if got := tel.BalanceOf(addrs[0]); got < 0 {
			t.Errorf("Teller.BalanceOf = %d", got)
		}
		// assume func (t grc20.Teller) Allowance(owner address, spender address) int64
		//   requires t != nil
		//   ensures  knownTeller(t) ==> result >= 0
		if got := tel.Allowance(addrs[0], addrs[1]); got < 0 {
			t.Errorf("Teller.Allowance = %d", got)
		}
	}(cross(cur))
}
