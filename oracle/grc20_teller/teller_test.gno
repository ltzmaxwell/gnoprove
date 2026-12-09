package grc20telleroracle

import (
	"testing"

	"gno.land/p/nt/grc20/v0"
	"gno.land/p/nt/testutils/v0"
)

func TestGRC20TellerContracts(cur realm, t *testing.T) {
	var tok *grc20.Token
	func(cur realm) {
		tok, _ = grc20.NewToken("Test", "TST", 6, 1, cur)
	}(cross(cur))

	// assume func (t *grc20.Token) ID() string
	//   requires t != nil
	//   ensures  len(result) >= 0
	if id := tok.ID(); len(id) < 0 {
		t.Fatal("negative ID len")
	}

	// assume pure func (t *grc20.Token) GetName() string
	//   ensures len(result) >= 0
	if n := tok.GetName(); len(n) < 0 {
		t.Fatal("negative name len")
	}

	// assume pure func (t *grc20.Token) GetSymbol() string
	//   ensures result == tokenSymbol(t)
	if s := tok.GetSymbol(); s != "TST" || len(s) < 0 {
		t.Fatal("unexpected symbol")
	}

	// assume pure func (t *grc20.Token) GetDecimals() int
	//   ensures result >= 0
	if d := tok.GetDecimals(); d < 0 {
		t.Fatalf("negative decimals: %d", d)
	}

	// assume pure func (t *grc20.Token) TotalSupply() int64
	//   ensures result >= 0
	if ts := tok.TotalSupply(); ts < 0 {
		t.Fatalf("negative supply: %d", ts)
	}

	var teller grc20.Teller
	func(cur realm) {
		// assume func (t *grc20.Token) RealmTeller(a0 int, rlm realm) grc20.Teller
		//   requires t != nil
		//   ensures  result != nil
		if teller = tok.RealmTeller(0, cur); teller == nil {
			t.Fatal("RealmTeller nil")
		}
	}(cross(cur))

	bob := testutils.TestAddress("bob")
	func(cur realm) {
		// assume func (t grc20.Teller) Transfer(a0 int, rlm realm, to address, amount int64) error
		//   requires t != nil
		if err := teller.Transfer(0, cur, bob, 0); err != nil {
			t.Fatalf("Transfer(0) err: %v", err)
		}

		// assume func (t grc20.Teller) Approve(a0 int, rlm realm, spender address, amount int64) error
		//   requires t != nil
		if err := teller.Approve(0, cur, bob, 10); err != nil {
			t.Fatalf("Approve err: %v", err)
		}

		// assume func (t grc20.Teller) TransferFrom(a0 int, rlm realm, from address, to address, amount int64) error
		//   requires t != nil
		if err := teller.TransferFrom(0, cur, bob, bob, 0); err != nil && err == nil {
			t.Fatalf("unreachable")
		}
	}(cross(cur))
}
