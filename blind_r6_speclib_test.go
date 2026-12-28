package main

import (
	"strings"
	"testing"
)

// TestBlindR6_Part2_SpeclibSoundness pins fixes for Round-2 Challenger #3
// speclib soundness findings F-10..F-17 and F-20.2.
func TestBlindR6_Part2_SpeclibSoundness(t *testing.T) {
	t.Run("F10_FormatUint_requires_non_negative_i", func(t *testing.T) {
		src := `package p
import "strconv"
// @ use "std/strconv"
func F(u uint64) string { return strconv.FormatUint(u, 10) }
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "function strconv_FormatUint(")
		if idx < 0 {
			t.Fatalf("strconv_FormatUint not emitted")
		}
		decl := vpr[idx:]
		if end := strings.Index(decl, "\n\n"); end >= 0 {
			decl = decl[:end]
		}
		if !strings.Contains(decl, "requires i >= 0") {
			t.Errorf("strconv_FormatUint must require i >= 0 so negative ghost ints cannot derive false:\n%s", decl)
		}
	})

	t.Run("F11_SplitPkgSubPath_uses_hash_separator", func(t *testing.T) {
		src := `package p
import "chain"
// @ use "chain/subpath"
func F(s string) (string, string, bool) { return chain.SplitPkgSubPath(s) }
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		// '#' is ASCII 35, ':' is ASCII 58.
		idx := strings.Index(vpr, "method chain_SplitPkgSubPath(")
		if idx < 0 {
			t.Fatalf("chain_SplitPkgSubPath not emitted")
		}
		decl := vpr[idx:]
		if end := strings.Index(decl, "\n\n"); end >= 0 {
			decl = decl[:end]
		}
		if !strings.Contains(decl, "Seq(35)") || strings.Contains(decl, "Seq(58)") {
			t.Errorf("chain_SplitPkgSubPath must split on '#' (Seq(35)), not ':' (Seq(58)):\n%s", decl)
		}
	})

	t.Run("F12_avl_objects_Iterate_preserves_keyOf_without_fabricating_injectivity", func(t *testing.T) {
		src := `package p
import "gno.land/p/nt/avl/v0"
// @ use "avl/objects" Item
type Item struct { n int }
var tree = avl.NewTree()
func Walk() {
	tree.Iterate("", "", func(k string, v any) bool { return false })
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		for _, m := range []string{
			"method avl_Tree_Iterate_Item(",
			"method avl_Tree_ReverseIterate_Item(",
			"method avl_Tree_IterateByOffset_Item(",
			"method avl_Tree_ReverseIterateByOffset_Item(",
		} {
			idx := strings.Index(vpr, m)
			if idx < 0 {
				t.Fatalf("%s not emitted", m)
			}
			decl := vpr[idx:]
			if end := strings.Index(decl, "\n\n"); end >= 0 {
				decl = decl[:end]
			}
			if strings.Contains(decl, "keyOf(t, obj(t, k)) == k") {
				t.Errorf("%s must not unconditionally fabricate keyOf(t, obj(t, k)) == k:\n%s", m, decl)
			}
			if !strings.Contains(decl, "keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))") {
				t.Errorf("%s should preserve old keyOf:\n%s", m, decl)
			}
		}
	})

	t.Run("F13_F14_banker_RemoveCoin_balance_req_canonicalBanker_and_subrealm_gate", func(t *testing.T) {
		src := `package p
import (
	"chain/banker"
)
// @ use "chain/banker"
func SubIssue(cur realm) {
	sub := cur.Sub("x")
	b := banker.NewBanker(banker.BankerTypeRealmIssue, sub)
	b.RemoveCoin(cur.Address(), "/gno.land/r/test/p:mytoken", 1)
}
func ReadArbitrary(b banker.Banker, a address) int64 {
	return b.GetCoin(a, "ugnot")
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		// F-13: RemoveCoin requires balance & total >= amount.
		rcIdx := strings.Index(vpr, "method banker_Banker_RemoveCoin(")
		if rcIdx < 0 {
			t.Fatalf("RemoveCoin not emitted")
		}
		rcDecl := vpr[rcIdx:]
		if end := strings.Index(rcDecl, "\n\n"); end >= 0 {
			rcDecl = rcDecl[:end]
		}
		if !strings.Contains(rcDecl, "coinbal(addr, denom) >= amount") || !strings.Contains(rcDecl, "coinTotal(denom) >= amount") {
			t.Errorf("RemoveCoin must require coinbal and coinTotal >= amount:\n%s", rcDecl)
		}
		if !strings.Contains(rcDecl, "canonicalBanker(b)") {
			t.Errorf("RemoveCoin must require canonicalBanker(b):\n%s", rcDecl)
		}
		// F-14a: GetCoin only guarantees coinbal when canonicalBanker(b).
		gcIdx := strings.Index(vpr, "function banker_Banker_GetCoin(")
		if gcIdx < 0 {
			t.Fatalf("GetCoin not emitted")
		}
		gcDecl := vpr[gcIdx:]
		if end := strings.Index(gcDecl, "\n\n"); end >= 0 {
			gcDecl = gcDecl[:end]
		}
		if !strings.Contains(gcDecl, "requires canonicalBanker(b)\n  ensures result == coinbal(addr, denom)") {
			t.Errorf("GetCoin must gate coinbal equivalence on canonicalBanker(b):\n%s", gcDecl)
		}
		// F-14b: Sub() inhales frameIsSub and NewBanker asserts bt == 2 || !frameIsSub(rlm).
		siIdx := strings.Index(vpr, "method SubIssue(")
		if siIdx < 0 {
			t.Fatalf("SubIssue not emitted")
		}
		siBody := vpr[siIdx:]
		if end := strings.Index(siBody, "\n}\n"); end >= 0 {
			siBody = siBody[:end]
		}
		if !strings.Contains(siBody, "inhale frameIsSub(") {
			t.Errorf("SubIssue must inhale frameIsSub on cur.Sub result:\n%s", siBody)
		}
		if !strings.Contains(siBody, "assert 3 == 2 || !frameIsSub(") {
			t.Errorf("SubIssue must assert bt == 2 || !frameIsSub(rlm) at NewBanker:\n%s", siBody)
		}
	})

	t.Run("F15_chain_Coins_slice_conversion_and_coinsort_refused_under_pure_AmountOf_validCoins", func(t *testing.T) {
		src1 := `package p
import "chain"
// @ use "chain/banker"
func MutViaConv(c chain.Coins) {
	raw := []chain.Coin(c)
	raw[0].Amount = 999
}
`
		_, tr1 := translateR2(t, src1)
		if !strings.Contains(strings.Join(tr1.refusals(), "\n"), "converting between chain.Coins") {
			t.Errorf("expected refusal for []chain.Coin(c) conversion under pure AmountOf/validCoins, got: %v", tr1.refusals())
		}

		src2 := `package p
import (
	"chain"
	"chain/banker"
	"gno.land/p/leon/coinsort/v0"
)
// @ use "chain/banker"
// @ use "coinsort/sort"
func SortValid(c chain.Coins) {
	_ = banker.NewReadonlyBanker()
	coinsort.SortByBalance(c)
}
`
		_, tr2 := translateR2(t, src2)
		if !strings.Contains(strings.Join(tr2.refusals(), "\n"), "coinsort") {
			t.Errorf("expected refusal for coinsort.SortByBalance under pure validCoins, got: %v", tr2.refusals())
		}
	})

	t.Run("F16_origsend_AmountOf_not_unconditionally_non_negative", func(t *testing.T) {
		src := `package p
import "chain"
// @ use "chain/origsend"
func Neg() int64 {
	c := chain.Coins{{Denom: "ugnot", Amount: -5}}
	return c.AmountOf("ugnot")
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "function chain_Coins_AmountOf(")
		if idx < 0 {
			t.Fatalf("chain_Coins_AmountOf not emitted")
		}
		decl := vpr[idx:]
		if end := strings.Index(decl, "\n\n"); end >= 0 {
			decl = decl[:end]
		}
		if strings.Contains(decl, "result >= 0") {
			t.Errorf("origsend AmountOf must NOT assert result >= 0 on arbitrary chain.Coins:\n%s", decl)
		}
	})

	t.Run("F17_grc20_Teller_non_negativity_gated_on_knownTeller", func(t *testing.T) {
		src := `package p
import "gno.land/p/nt/grc20/v0"
// @ use "grc20/ledger"
// @ use "grc20/reg"
func ReadArbitrary(tel grc20.Teller, owner address) int64 {
	return tel.BalanceOf(owner)
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		for _, m := range []string{"grc20_Teller_TotalSupply", "grc20_Teller_BalanceOf", "grc20_Teller_Allowance"} {
			idx := strings.Index(vpr, "method "+m+"(")
			if idx < 0 {
				t.Fatalf("%s not emitted", m)
			}
			decl := vpr[idx:]
			if end := strings.Index(decl, "\n\n"); end >= 0 {
				decl = decl[:end]
			}
			if !strings.Contains(decl, "knownTeller(t) ==> res0 >= 0") {
				t.Errorf("%s must gate >= 0 on knownTeller(t):\n%s", m, decl)
			}
		}
	})

	t.Run("F20_blog_post_no_unqualified_checkErr_and_samePkg_assumed_never_oracleChecked", func(t *testing.T) {
		src := `package p
// @ use "blog/post"
func checkErr(err error) { _ = err }
func F(err error) { checkErr(err) }
`
		_, tr := translateR2(t, src)
		for _, oc := range tr.oracleChecked {
			if oc == "checkErr" {
				t.Errorf("blog/post must not declare or oracle-credit an unqualified checkErr")
			}
		}
		// Even an explicit local `assume func` with oracle-matching text must never be oracleChecked.
		src2 := `package p
// @ assume func checkErr(err error)
// @   ensures err == nil
func F(err error) { checkErr(err) }
`
		_, tr2 := translateR2(t, src2)
		for _, oc := range tr2.oracleChecked {
			if oc == "checkErr" {
				t.Errorf("same-package assume func must never be reported as oracleChecked")
			}
		}
	})
}
