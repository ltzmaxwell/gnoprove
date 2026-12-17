package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func translateR2(t *testing.T, src string) (string, *translator) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "poc.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{p}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	return vpr, tr
}

func TestBlindR2_B1_MultiReturnReentrancyHavocAndInv(t *testing.T) {
	src := `package p
// @ invariant secret >= 0
var secret = 42

func Clobber() { secret = 0 }

// @ ensures secret == 42
func MultiReturnReentry(cb func() (int, int)) (int, int) {
	secret = 42
	return cb()
}
`
	vpr, tr := translateR2(t, src)
	if len(tr.refusals()) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.refusals())
	}
	// MultiReturnReentry must emit exhale/inhale havoc on globals().glob_secret around cb().
	idx := strings.Index(vpr, "method MultiReturnReentry(")
	if idx < 0 {
		t.Fatalf("MultiReturnReentry not emitted")
	}
	body := vpr[idx:]
	if next := strings.Index(body[1:], "\nmethod "); next >= 0 {
		body = body[:next+1]
	}
	if !strings.Contains(body, "exhale acc(globals().glob_secret") {
		t.Errorf("MultiReturnReentry omits reentrancy havoc exhale on globals().glob_secret:\n%s", body)
	}
	if !strings.Contains(body, "assert globals().glob_secret >= 0") && !strings.Contains(body, "exhale globals().glob_secret >= 0") {
		t.Errorf("MultiReturnReentry omits pre-call realm invariant check before cb():\n%s", body)
	}
}

func TestBlindR2_B2_NoreentryLatchHoles(t *testing.T) {
	t.Run("regex_bypass_or_true_rejected", func(t *testing.T) {
		src := `package p
// @ noreentry executing
var executing bool
var balance int

/*@
contract Cb()
  ensures true
@*/

// @ requires !executing || true
func SetBalance(v int) {
	balance = v
}

// @ requires !executing
// @ requires cb is Cb
// @ ensures  balance == old(balance)
func Withdraw(cb func()) {
	executing = true
	cb()
	executing = false
}
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "noreentry executing") {
			t.Errorf("expected `noreentry executing` to be rejected when SetBalance requires `!executing || true`, got refusals: %q", joined)
		}
	})

	t.Run("unset_latch_emits_assert_before_dynamic_call", func(t *testing.T) {
		src := `package p
// @ noreentry executing
var executing bool
var balance int

/*@
contract Cb()
  ensures true
@*/

// @ requires !executing
func SetBalance(v int) {
	balance = v
}

// @ requires !executing
// @ requires cb is Cb
// @ ensures  balance == old(balance)
func Withdraw(cb func()) {
	cb()
	executing = true
	executing = false
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "method Withdraw(")
		if idx < 0 {
			t.Fatalf("Withdraw not emitted")
		}
		body := vpr[idx:]
		if next := strings.Index(body[1:], "\nmethod "); next >= 0 {
			body = body[:next+1]
		}
		callPos := strings.Index(body, "Cb_call(")
		assertPos := strings.Index(body, "assert globals().glob_executing")
		if assertPos < 0 || (callPos >= 0 && assertPos > callPos) {
			t.Errorf("expected `assert globals().glob_executing` BEFORE Cb_call in latched method Withdraw:\n%s", body)
		}
	})
}

func TestBlindR2_B3_InitPrefixCollision(t *testing.T) {
	src := `package p

/*@
contract Cb()
  requires true
  ensures  true
@*/

type Hook interface {
	Notify()
}

var balance = 100

type init_vault struct{}

func (init_vault) Drain() { balance = 0 }

func GetVault() init_vault { return init_vault{} }

// @ requires cb is Cb
// @ ensures  balance == old(balance)
func Withdraw(cb func()) {
	cb()
}

func Trigger(h Hook) {
	Withdraw(func() {
		h.Notify()
	})
}
`
	vpr, tr := translateR2(t, src)
	if len(tr.refusals()) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.refusals())
	}
	if tr.isInitOnlyGlobal("balance") {
		t.Errorf("isInitOnlyGlobal mistook init_vault_Drain for init()")
	}
	idx := strings.Index(vpr, "method Withdraw(")
	if idx < 0 {
		t.Fatalf("Withdraw not emitted")
	}
	body := vpr[idx:]
	if next := strings.Index(body[1:], "\nmethod "); next >= 0 {
		body = body[:next+1]
	}
	if !strings.Contains(body, "exhale acc(globals().glob_balance") {
		t.Errorf("isInitOnlyGlobal mistook init_vault_Drain for init() and suppressed havoc on glob_balance:\n%s", body)
	}
}

func TestBlindR2_B4_ForeignInterfaceAssumeSetsDynamic(t *testing.T) {
	src := `package p

import "gno.land/p/nt/grc20/v0"

// @ use "grc20/ledger"
// @ use "grc20/reg"

var balance = 100

func SetBalance(v int) { balance = v }

// @ requires t != nil
// @ ensures  balance == old(balance)
func CheckSupply(t grc20.Teller) int64 {
	return t.TotalSupply()
}
`
	vpr, tr := translateR2(t, src)
	if len(tr.refusals()) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.refusals())
	}
	if !tr.dynamic["grc20_Teller_TotalSupply"] {
		t.Errorf("expected foreign interface assume func grc20_Teller_TotalSupply to be marked dynamic")
	}
	idx := strings.Index(vpr, "method CheckSupply(")
	if idx < 0 {
		t.Fatalf("CheckSupply not emitted")
	}
	body := vpr[idx:]
	if next := strings.Index(body[1:], "\nmethod "); next >= 0 {
		body = body[:next+1]
	}
	if !strings.Contains(body, "exhale acc(globals().glob_balance") {
		t.Errorf("CheckSupply omitted reentrancy havoc around foreign interface call grc20.Teller.TotalSupply:\n%s", body)
	}
}

func TestBlindR2_B6_ExportedTypeInvZeroValueChecked(t *testing.T) {
	src := `package p

// @ invariant Vault(v): v.min >= 10
type Vault struct {
	min int
}

func NewVault() *Vault { return &Vault{min: 10} }

// @ ensures result >= 10
func (v *Vault) Min() int { return v.min }
`
	vpr, tr := translateR2(t, src)
	if len(tr.refusals()) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.refusals())
	}
	if !strings.Contains(vpr, "method typeInvZero_Vault(") {
		t.Errorf("expected synthetic zero-value check `method typeInvZero_Vault()` for exported struct Vault:\n%s", vpr)
	}
}

func TestBlindR2_B6b_ExportedGlobalInvRefused(t *testing.T) {
	src := `// @ invariant Balance >= 0
package p

var Balance = 10

// @ ensures result >= 0
func Read() int { return Balance }
`
	_, tr := translateR2(t, src)
	joined := strings.Join(tr.refusals(), "\n")
	if !strings.Contains(joined, "exported package variable Balance") {
		t.Errorf("expected refusal for exported package variable in invariant, got refusals=%q", joined)
	}
}

func TestBlindR2_B7_TypeInvSignatureHolderRefused(t *testing.T) {
	src := `package p

// @ invariant vault(v): v.bal >= 0
type vault struct {
	bal int
}

func MakeClosure() func() *vault {
	return func() *vault { return &vault{bal: -999} }
}

// @ ensures result >= 0
func (v *vault) Balance() int { return v.bal }
`
	_, tr := translateR2(t, src)
	if len(tr.refusals()) == 0 {
		t.Errorf("expected refusal for type invariant when exported function returns `func() *vault`")
	}
}

func TestBlindR2_B8_D4_AliasedGrantsAfterInvariants(t *testing.T) {
	t.Run("typeinv_two_params_reports_separation_premise", func(t *testing.T) {
		src := `package p

// @ invariant vault(v): v.bal >= 0
type vault struct {
	bal int
}

func NewVault(n int) *vault {
	if n < 0 { n = 0 }
	return &vault{bal: n}
}

// @ requires amt >= 0 && amt <= a.bal
// @ ensures  a.bal + b.bal == old(a.bal) + old(b.bal)
func (a *vault) Transfer(b *vault, amt int) {
	a.bal = a.bal - amt
	b.bal = b.bal + amt
}
`
		_, tr := translateR2(t, src)
		hasSep := false
		for _, pr := range tr.premises {
			if strings.Contains(pr, "separation:") && strings.Contains(pr, "a != b") {
				hasSep = true
			}
		}
		if !hasSep && len(tr.refusals()) == 0 {
			t.Errorf("expected separation premise `a != b` (or refusal) for two *vault params with type invariant, got premises=%v refusals=%v", tr.premises, tr.refusals())
		}
	})

	t.Run("realm_inv_param_global_alias_refused", func(t *testing.T) {
		src := `package p

type Box struct{ x int }

// @ invariant g != nil && owns(g.x) && g.x >= 0
var g = &Box{x: 1}

func GetBox() *Box { return g }

// @ requires p != nil && owns(p.x)
// @ ensures  owns(p.x)
func Mutate(p *Box) { p.x = -999 }
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "requires over p and g is unsupported") {
			t.Errorf("expected param/global alias refusal when global grant is in // @ invariant, got refusals=%q", joined)
		}
	})
}

func TestBlindR2_B9_RuleBypassAvlStructClosure(t *testing.T) {
	t.Run("avl_tree_write_without_cur_refused", func(t *testing.T) {
		src := `package p

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"
// @ rule onlyOwner: cur.Previous().Address() == owner || total(balances) == old(total(balances))

var owner address
var balances = avl.NewTree()

func UnauthorizedMint(to string, amt int64) {
	balances.Set(to, amt)
}
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "rule onlyOwner") {
			t.Errorf("expected rule onlyOwner refusal on non-crossing avl.Tree write, got refusals=%q", joined)
		}
	})

	t.Run("struct_pointer_field_write_without_cur_refused", func(t *testing.T) {
		src := `package p

type State struct{ bal int }

// @ rule onlyOwner: cur.Previous().Address() == owner || state.bal == old(state.bal)

var owner address
var state = &State{bal: 100}

func Steal() {
	state.bal = 0
}
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "rule onlyOwner") {
			t.Errorf("expected rule onlyOwner refusal on non-crossing struct-pointer field write, got refusals=%q", joined)
		}
	})

	t.Run("escaping_closure_from_crossing_entry_refused", func(t *testing.T) {
		src := `package p

// @ rule onlyOwner: cur.Previous().Address() == owner || balance == old(balance)

var owner address
var balance = 100

func GetSteal(cur realm) func() {
	return func() {
		balance = 0
	}
}
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "rule onlyOwner") {
			t.Errorf("expected rule onlyOwner refusal on escaping closure writing balance, got refusals=%q", joined)
		}
	})
}
