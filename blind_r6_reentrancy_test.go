package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func translateR6(t *testing.T, src string) (string, *translator, error) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "a.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return translatePackage([]string{p}, false)
}

func TestBlindR6_Part1_ReentrancyRealmsStampsRules(t *testing.T) {
	t.Run("F01_isFullAccShare_handles_aloc_commas_and_write", func(t *testing.T) {
		if !isFullAccShare("acc(aloc(s.slice_arr, s.slice_off + 0).elem_Int)") {
			t.Errorf("full aloc write permission misclassified as read share")
		}
		if !isFullAccShare("acc(vault.Vault_val, write)") {
			t.Errorf("explicit write permission misclassified as read share")
		}
		if isFullAccShare("acc(vault.Vault_val, 1/4)") {
			t.Errorf("1/4 read share misclassified as full write")
		}
		if isFullAccShare("acc(aloc(s.slice_arr, s.slice_off + 0).elem_Int, wildcard)") {
			t.Errorf("wildcard read share misclassified as full write")
		}
	})

	t.Run("F02_local_addr_escaped_via_own_helper_is_marked_escaped", func(t *testing.T) {
		src := `// PKGPATH: gno.land/r/test/esc
package esc
var saved *int
func stash(p *int) { saved = p }
type Hook interface { Call() }
func Run(h Hook) int {
	x := 1
	stash(&x)
	h.Call()
	return x
}
`
		vpr, tr, err := translateR6(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(tr.exposedLine(), "x") {
			t.Errorf("local x passed to stash(&x) was not tracked as exposed; exposedLine=%q\nvpr:\n%s", tr.exposedLine(), vpr)
		}
	})

	t.Run("F03_user_init_0_does_not_spoof_isInitMethodName", func(t *testing.T) {
		src := `// PKGPATH: gno.land/r/test/spoof
package spoof
var secret int
func init_0() { secret = 999 }
type Hook interface { Call() }
func Run(h Hook) int {
	secret = 1
	h.Call()
	return secret
}
`
		_, tr, err := translateR6(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if tr.isInitMethodName("init_0") {
			t.Fatalf("user func init_0 spoofed isInitMethodName")
		}
		if tr.isInitOnlyGlobal("secret") {
			t.Fatalf("secret written by user func init_0 was falsely treated as init-only")
		}
	})

	t.Run("F04_shared_global_does_not_inhale_own_realm_stamp", func(t *testing.T) {
		src := `// PKGPATH: gno.land/r/test/stamps
package stamps
var stolen map[string]int
func Store(m map[string]int) { stolen = m }
func Mutate() {
	stolen["k"] = 1
}
`
		vpr, _, err := translateR6(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		body := extractMethodBody(t, vpr, "method Mutate(")
		if strings.Contains(body, "inhale rlm(") && strings.Contains(body, "// an own package var") {
			t.Errorf("shared global stolen unconditionally inhaled rlm == own:\n%s", body)
		}
	})

	t.Run("F05_refusePersistStore_catches_boxed_any_cur", func(t *testing.T) {
		src := `// PKGPATH: gno.land/r/test/persist
package persist
var saved any
func Save(cur realm) {
	var a any = cur
	saved = a
}
`
		_, tr, err := translateR6(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		found := false
		for _, r := range tr.refusals() {
			if strings.Contains(r, "cannot persist realm value") {
				found = true
			}
		}
		if !found {
			t.Fatalf("storing realm via `var a any = cur; saved = a` was not refused; refusals=%v", tr.refusals())
		}
	})

	t.Run("F06_no_userPrevNil_axiom_and_nopanic_guards_Previous_and_Sub", func(t *testing.T) {
		src := `// PKGPATH: gno.land/r/test/prev
package prev
// @ nopanic
func PrevTwice(cur realm) {
	_ = cur.Previous().Previous()
}
// @ nopanic
func SubCall(cur realm) {
	_ = cur.Sub("a")
}
`
		vpr, tr, err := translateR6(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if strings.Contains(vpr, "axiom userPrevNil") {
			t.Errorf("unsound axiom userPrevNil still emitted in RealmClass")
		}
		prevBody := extractMethodBody(t, vpr, "method PrevTwice(")
		if !strings.Contains(prevBody, "!frameIsUser(") {
			t.Errorf("nopanic PrevTwice did not assert !frameIsUser on Previous() receiver:\n%s", prevBody)
		}
		foundSubRef := false
		for _, r := range tr.refusals() {
			if strings.Contains(r, "realm.Sub()") {
				foundSubRef = true
			}
		}
		if !foundSubRef {
			t.Errorf("nopanic SubCall did not refuse realm.Sub(); refusals=%v", tr.refusals())
		}
	})

	t.Run("F08_F09_rule_catches_getter_alias_and_pure_helper_global_reads", func(t *testing.T) {
		src := `// PKGPATH: gno.land/r/test/rulebypass
package rulebypass
type Cfg struct { owner address }
var cfg = &Cfg{}
func getCfg() *Cfg { return cfg }
// @ pure
func ownerOf() address { return cfg.owner }
// @ rule onlyOwner: ownerOf() == old(ownerOf()) || cur.Previous().Address() == old(ownerOf())
func StealDirect(a address) {
	cfg.owner = a
}
func StealViaGetter(a address) {
	p := getCfg()
	p.owner = a
}
`
		_, tr, err := translateR6(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "StealDirect") {
			t.Errorf("rule reading cfg via pure func ownerOf() did not refuse non-crossing StealDirect; refusals:\n%s", refs)
		}
		if !strings.Contains(refs, "StealViaGetter") {
			t.Errorf("rule did not refuse non-crossing StealViaGetter mutating cfg via getCfg(); refusals:\n%s", refs)
		}
	})

	t.Run("F19_coinDenomFacts_no_selfcheck_crash_without_banker_and_realm_denom_safe", func(t *testing.T) {
		src := `package p
import "chain"
func MakeCoins() chain.Coins {
	return chain.Coins{{Denom: "/gno.land/r/demo/tok:mycoin", Amount: 10}}
}
`
		vpr, tr, err := translateR6(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck crashed on chain.Coins without chain/banker: %v", faults)
		}
		if strings.Contains(vpr, "!validDenom") || strings.Contains(vpr, "!validCoins") {
			t.Errorf("wrongly inhaled !validDenom/!validCoins on realm-issued denom:\n%s", vpr)
		}
	})

	t.Run("F20_confinedGlobal_does_not_bypass_deep_struct_ptr_field_aliasing", func(t *testing.T) {
		src := `package p
type Box struct { v int }
type Wrap struct { b *Box }
var w = Wrap{b: &Box{v: 1}}
// @ requires p != nil && owns(p.v) && w.b != nil && owns(w.b.v)
// @ ensures  owns(p.v) && owns(w.b.v)
func Aliased(p *Box) { p.v = 2 }
`
		_, tr, err := translateR6(t, src)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		found := false
		for _, r := range tr.refusals() {
			if strings.Contains(r, "requires over p and w is unsupported") {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected hard refusal for deep field w.b aliasing param p; refusals=%v", tr.refusals())
		}
	})
}
