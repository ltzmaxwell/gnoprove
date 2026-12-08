package main

import (
	"strings"
	"testing"
)

// TestOriginSend pins the origin-send frame relation (T125): both fixtures
// translate, and the bad one keeps the same bound with a lower carry.
func TestOriginSend(t *testing.T) {
	good, tr := realmRun(t, "c125-originsend", "v.gno")
	if len(tr.errs) > 0 {
		t.Errorf("c125-originsend: refused: %v", tr.errs)
	}
	bad, tr := realmRun(t, "c125-originsend_bad", "v.gno")
	if len(tr.errs) > 0 {
		t.Errorf("c125-originsend_bad: refused: %v", tr.errs)
	}
	for _, vpr := range []string{good, bad} {
		if !strings.Contains(vpr, "function originSend(") {
			t.Error("missing the nullary originSend frame relation")
		}
		if !strings.Contains(vpr, "originSpent") {
			t.Error("missing the originSpent ghost")
		}
		if !strings.Contains(vpr, "banker_Banker_SendCoins") {
			t.Error("missing the SendCoins call")
		}
	}
	if !strings.Contains(good, ">= 100") || !strings.Contains(bad, ">= 50") {
		t.Errorf("wrong carry preconditions:\n%s\n---\n%s", good, bad)
	}
}

// TestOriginCreditPremiseOnce pins the origin-credit model rule as a package
// premise: two crossing functions record it once, not once per entry.
func TestOriginCreditPremiseOnce(t *testing.T) {
	vpr, tr := realmRun(t, "c125-origincredit", "v.gno")
	if len(tr.errs) > 0 {
		t.Errorf("c125-origincredit: refused: %v", tr.errs)
	}
	for _, fn := range []string{"SendA", "SendB"} {
		if !strings.Contains(vpr, fn) {
			t.Errorf("c125-origincredit: missing crossing function %s", fn)
		}
	}
	const want = "the keeper credits the message's coins to the target realm before the call (banker: origin credit)"
	n := 0
	for _, p := range tr.premises {
		if p == want {
			n++
		}
	}
	if n != 1 {
		t.Errorf("origin-credit premise listed %d times, want 1: %q", n, tr.premises)
	}
}

// TestOriginCreditOnlyWhereBankHeld pins the inhale to crossing functions
// whose preconditions hold Bank(); one that does not gets no credit fact.
func TestOriginCreditOnlyWhereBankHeld(t *testing.T) {
	vpr, tr := realmRun(t, "c125-origincredit2", "v.gno")
	if len(tr.errs) > 0 {
		t.Errorf("c125-origincredit2: refused: %v", tr.errs)
	}
	const inhale = "frameIsUserCall(framePrev(frameOf(cur))) ==>"
	with := vpr[strings.Index(vpr, "method WithBank("):]
	with = with[:strings.Index(with, "method WithoutBank(")]
	without := vpr[strings.Index(vpr, "method WithoutBank("):]
	if !strings.Contains(with, inhale) {
		t.Error("WithBank lacks the origin-credit inhale")
	}
	if strings.Contains(without, inhale) {
		t.Error("WithoutBank wrongly gets the origin-credit inhale")
	}
}

// TestValidCoins pins the variable-amount literal fact: with every denom
// constant and sorted, validity is exactly the amounts being positive.
func TestValidCoins(t *testing.T) {
	vpr := realmText(t, "c125-coinsvar", "v.gno")
	if !strings.Contains(vpr, "validCoins(") {
		t.Error("missing the validCoins literal fact")
	}
	if !strings.Contains(vpr, "== (amount > 0)") {
		t.Errorf("the variable amount does not decide validity:\n%s", vpr)
	}
}

// TestAmountOf pins the variable-amount AmountOf fact: a literal with a
// constant denom and a variable amount states AmountOf exactly.
func TestAmountOf(t *testing.T) {
	vpr := realmText(t, "c125-coinsvar", "v.gno")
	const want = "chain_Coins_AmountOf(tmp1, d) == (d == Seq(117, 103, 110, 111, 116) ? amount : 0)"
	if !strings.Contains(vpr, want) {
		t.Errorf("missing the variable-amount AmountOf fact:\n%s", vpr)
	}
}

// TestConserve pins the cross-realm conservation claim in B's Receive.
func TestConserve(t *testing.T) {
	if _, tr := realmRun(t, "c125-conserve", "v.gno"); len(tr.errs) > 0 {
		t.Errorf("c125-conserve caller: refused: %v", tr.errs)
	}
	vpr, tr := realmRun(t, "c125-conserve", "r.gno")
	if len(tr.errs) > 0 {
		t.Errorf("c125-conserve Receive: refused: %v", tr.errs)
	}
	for _, want := range []string{
		"coinbal(a, Seq(117, 103, 110, 111, 116))",
		"coinbal(b, Seq(117, 103, 110, 111, 116))",
		"coinbal(c, Seq(117, 103, 110, 111, 116))",
		"banker_Banker_SendCoins",
		"old(",
	} {
		if !strings.Contains(vpr, want) {
			t.Errorf("c125-conserve: missing %q", want)
		}
	}
}
