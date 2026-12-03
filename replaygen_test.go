package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// frozenWugnotCert is a frozen fixture: the corpus cert is FAILED since T345.
const frozenWugnotCert = "testdata/replay/wugnot.cert.json"

// The replay plan of the annotated wugnot: which clauses a replay can
// evaluate, rewritten over arguments, caller and getters, and which not.
func TestReplayPlanWugnot(t *testing.T) {
	plan, err := buildReplayPlan(frozenWugnotCert, "corpus/gno.land/r/gnoland/wugnot/wugnot.gno")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range plan.Clauses {
		got[c.Func+" "+c.Kind+" "+c.Text] = c.Expr
	}
	for k, want := range map[string]string{
		"Withdraw ensures amount >= wugnotMinDeposit":                                                       "amount >= 1",
		"Withdraw ensures wbal(Token, adm, callerOf(cur)) == old(wbal(Token, adm, callerOf(cur))) - amount": "BalanceOf(gnoproveCaller) == gnoproveOld0-amount",
		"Deposit ensures wsupply(Token, adm) - old(wsupply(Token, adm)) >= ugnotMinDeposit":                 "TotalSupply()-gnoproveOld0 >= 1000",
		"Approve requires amount >= 0":                                                                      "amount >= 0",
	} {
		if got[k] != want {
			t.Errorf("%s: got %q, want %q", k, got[k], want)
		}
	}
	if len(plan.Clauses) != 9 {
		t.Errorf("%d clauses, want 9", len(plan.Clauses))
	}
	why := map[string]string{}
	for _, n := range plan.NotChecked {
		why[n.Func+" "+n.Text] = n.Why
	}
	if !strings.Contains(why["BalanceOf result == wbal(Token, adm, owner)"], "with itself") {
		t.Errorf("the getter's bridge clause: %q", why["BalanceOf result == wbal(Token, adm, owner)"])
	}
}

// A certificate is for its source: one changed byte and there is no plan.
func TestReplayPlanSourceDiffers(t *testing.T) {
	src, err := os.ReadFile("corpus/gno.land/r/gnoland/wugnot/wugnot.gno")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "wugnot.gno")
	os.WriteFile(path, append(src, '\n'), 0o644)
	if _, err := buildReplayPlan(frozenWugnotCert, path); err == nil || !strings.Contains(err.Error(), "SOURCE DIFFERS") {
		t.Fatalf("got %v, want SOURCE DIFFERS", err)
	}
}
