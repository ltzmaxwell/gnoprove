package main

import (
	"strings"
	"testing"
)

// TestBlindR9_Part1_CoreSemanticsAndCoins pins fixes for Round-3 Challenger A
// findings C-01, C-02, C-03, C-04, C-05, C-09, C-10, C-12, C-13, and H-01.
func TestBlindR9_Part1_CoreSemanticsAndCoins(t *testing.T) {
	t.Run("C01_range_append_with_mutation_refused", func(t *testing.T) {
		src := `package p
func RangeAppendRealloc() bool {
	s := make([]int, 2, 2)
	s[0] = 1
	s[1] = 2
	for i, v := range s {
		if i == 1 {
			return v == s[i]
		}
		s = append(s, 3)
		s[1] = 200
	}
	return true
}
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "Go snapshots the slice header at loop entry") {
			t.Errorf("expected C-01 refusal when ranging over slice mutated & appended in body, got: %v", tr.refusals())
		}
	})

	t.Run("C02_implicit_chain_coins_slice_aliasing_refused", func(t *testing.T) {
		src := `package p
import "chain"
// @ use "chain/origsend"
func MutateViaAssign(c chain.Coins) int64 {
	var s []chain.Coin = c
	s[0] = chain.Coin{Denom: "ugnot", Amount: 999}
	return c.AmountOf("ugnot")
}
func MutateViaCall(c chain.Coins) int64 {
	take(c)
	return c.AmountOf("ugnot")
}
func take(s []chain.Coin) {}
func RetAsSlice(c chain.Coins) []chain.Coin { return c }
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if strings.Count(joined, "aliasing between chain.Coins and another slice type") < 3 {
			t.Errorf("expected C-02 refusal on assign, call, and return aliasing chain.Coins <-> []chain.Coin, got: %v", tr.refusals())
		}
	})

	t.Run("C03_unslotted_struct_func_field_does_not_bind_param_callback", func(t *testing.T) {
		src := `package p
/*@
contract AlwaysZero() int
  ensures result == 0
@*/
type Holder struct { cb func() int }
// @ requires cb is AlwaysZero
func Exploit(cb func() int) int {
	h := &Holder{cb: func() int { return 999 }}
	return h.cb()
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "method Exploit(")
		if idx < 0 {
			t.Fatal("Exploit not emitted")
		}
		body := vpr[idx:]
		if strings.Contains(body, "AlwaysZero_call(h.Holder_cb)") {
			t.Errorf("C-03 regression: unslotted field h.cb() bound to parameter callback AlwaysZero_call:\n%s", body)
		}
	})

	t.Run("C04_coin_lit_does_not_reevaluate_side_effect_amount", func(t *testing.T) {
		src := `package p
import "chain"
// @ use "chain/origsend"
var calls int64
func inc() int64 { calls++; return calls }
func SideEffectCoinLit() int64 {
	calls = 0
	_ = chain.Coins{{Denom: "ugnot", Amount: inc()}}
	return calls
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "method SideEffectCoinLit(")
		if idx < 0 {
			t.Fatal("SideEffectCoinLit not emitted")
		}
		body := vpr[idx:]
		if n := strings.Count(body, ":= inc("); n != 1 {
			t.Errorf("C-04 regression: expected inc() to be called exactly once, got %d times:\n%s", n, body)
		}
	})

	t.Run("C05_uint256_ops_requires_write_arr_on_mutators", func(t *testing.T) {
		src := `package p
import "gno.land/p/onbloc/uint256/v0"
// @ use "uint256/ops"
func Mutate() bool {
	z := uint256.NewUint(1)
	a := *z
	z.SetUint64(999)
	b := *z
	return a == b
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if strings.Contains(vpr, "acc(res0.uint256_Uint_arr, wildcard)") {
			t.Errorf("C-05 regression: NewUint still grants wildcard arr permission")
		}
		idx := strings.Index(vpr, "method uint256_Uint_SetUint64(")
		if idx < 0 || !strings.Contains(vpr[idx:idx+250], "acc(z.uint256_Uint_arr)") {
			t.Errorf("C-05 regression: SetUint64 missing requires/ensures acc(z.uint256_Uint_arr)")
		}
	})

	t.Run("C09_return_stmt_clears_refAlias_and_boxes_captured_named_result", func(t *testing.T) {
		src := `package p
type S struct { X int }
var g1 = S{X: 1}
var g2 = S{X: 2}
func ReturnStaleRefAlias() (p *S, seen bool) {
	g1 = S{X: 1}
	p = &g1
	defer func() {
		seen = (p == &g1)
	}()
	return &g2, false
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "method ReturnStaleRefAlias(")
		if idx < 0 {
			t.Fatal("ReturnStaleRefAlias not emitted")
		}
		body := vpr[idx:]
		if strings.Contains(body, "globals().glob_g1 == globals().glob_g1") {
			t.Errorf("C-09 regression: stale refAlias left glob_g1 == glob_g1 in defer:\n%s", body)
		}
	})

	t.Run("C10_named_slice_lit_tagged_named_and_retagged_on_conversion", func(t *testing.T) {
		src := `package p
type MySlice []int
func F() bool {
	ms := MySlice{1}
	var x any = ms
	_, ok1 := x.(MySlice)
	var s []int = ms
	var y any = s
	_, ok2 := y.([]int)
	return ok1 && ok2
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "gnoRetag(") {
			t.Errorf("C-10 regression: expected gnoRetag when boxing converted slice types")
		}
	})

	t.Run("C12_coin_lit_duplicate_denom_does_not_sum_AmountOf", func(t *testing.T) {
		src := `package p
import "chain"
// @ use "chain/origsend"
func Dup() int64 {
	c := chain.Coins{{Denom: "ugnot", Amount: 10}, {Denom: "ugnot", Amount: 20}}
	return c.AmountOf("ugnot")
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "method Dup(")
		if idx < 0 {
			t.Fatal("Dup not emitted")
		}
		if strings.Contains(vpr[idx:], "chain_Coins_AmountOf(") && strings.Contains(vpr[idx:], "10 + 20") {
			t.Errorf("C-12 regression: duplicate denoms were summed into AmountOf:\n%s", vpr[idx:])
		}
	})

	t.Run("C13_coin_lit_keyed_sparse_and_unsorted_not_validCoins", func(t *testing.T) {
		src := `package p
import (
	"chain"
	"chain/banker"
)
// @ use "chain/banker"
func Sparse(cur realm, to address) {
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	c := chain.Coins{1: {Denom: "ugnot", Amount: 10}}
	b.SendCoins(cur.Address(), to, c)
}
func Unsorted(cur realm, to address) {
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	c := chain.Coins{1: {Denom: "uatom", Amount: 5}, 0: {Denom: "ugnot", Amount: 10}}
	b.SendCoins(cur.Address(), to, c)
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		for _, fn := range []string{"method Sparse(", "method Unsorted("} {
			idx := strings.Index(vpr, fn)
			if idx < 0 {
				t.Fatalf("%s not emitted", fn)
			}
			chunk := vpr[idx:]
			if next := strings.Index(chunk[1:], "\nmethod "); next > 0 {
				chunk = chunk[:next+1]
			}
			if !strings.Contains(chunk, "inhale !validCoins(") {
				t.Errorf("C-13 regression: %s did not inhale !validCoins:\n%s", fn, chunk)
			}
		}
	})

	t.Run("H01_implicit_unnamed_struct_to_slotted_named_struct_refused_and_plain_adapted", func(t *testing.T) {
		slotted := `package p
/*@
contract AlwaysZero() int
  ensures result == 0
@*/
type box struct {
	// @ slot AlwaysZero
	fn func() int
}
func Bad() int {
	u := struct{ fn func() int }{fn: func() int { return 999 }}
	var b box = u
	return b.fn()
}
`
		_, tr := translateR2(t, slotted)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "holds the slot") {
			t.Errorf("H-01 regression: expected holdsSlot refusal on implicit unnamed->slotted struct assign, got: %v", tr.refusals())
		}

		plain := `package p
type pair struct { a int }
// @ ensures res0 == 7
func Good() int {
	u := struct{ a int }{a: 7}
	var b pair = u
	return b.a
}
`
		vpr, tr2 := translateR2(t, plain)
		if len(tr2.refusals()) > 0 {
			t.Fatalf("unexpected refusals on plain unnamed->named struct assign: %v", tr2.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed on adapted struct assign: %v", faults)
		}
		if !strings.Contains(vpr, "pair_v_mk(") {
			t.Errorf("expected pair_v_mk rebuild for unnamed->named struct assign")
		}
	})
}
