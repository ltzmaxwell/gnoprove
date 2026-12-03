package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutoFoldInsertsUnfoldAndFold(t *testing.T) {
	src := `// @ invariant P(x)
package p

var x *T

type T struct{ n int }

/*@
predicate P(t *T) { acc(t.n) && t.n >= 0 }
@*/

func init() {
	x = &T{n: 0}
	// @ fold P(x)
}

func Inc() {
	x.n = x.n + 1
}

// Manual fold/unfold must not be duplicated.
func GetManual() int {
	// @ unfold P(x)
	// @ after fold P(x)
	return x.n
}
`
	p := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	// Default (autoFold=false): Inc has no unfold/fold.
	autoFold = false
	vprOff, tr, err := translatePackage([]string{p}, false)
	if err != nil || len(tr.errs) > 0 {
		t.Fatalf("off: %v %v", err, tr.errs)
	}
	if strings.Contains(methodHeadOf(vprOff, "Inc"), "unfold P(") {
		t.Fatalf("autoFold=false unexpectedly inserted unfold in Inc:\n%s", methodHeadOf(vprOff, "Inc"))
	}

	// With autoFold=true: Inc gets unfold at entry and fold at exit; GetManual is untouched; selfCheck passes.
	autoFold = true
	defer func() { autoFold = false }()
	vprOn, tr2, err := translatePackage([]string{p}, false)
	if err != nil || len(tr2.errs) > 0 {
		t.Fatalf("on: %v %v", err, tr2.errs)
	}
	if faults := selfCheck(vprOn); len(faults) > 0 {
		t.Fatalf("selfCheck failed after auto-fold: %v\n%s", faults, vprOn)
	}
	inc := methodHeadOf(vprOn, "Inc")
	if !strings.Contains(inc, "unfold P(globals().glob_x) // auto-fold") ||
		!strings.Contains(inc, "fold P(globals().glob_x) // auto-fold") {
		t.Errorf("Inc missing auto-fold statements:\n%s", inc)
	}
	manual := methodHeadOf(vprOn, "GetManual")
	if strings.Contains(manual, "// auto-fold") {
		t.Errorf("GetManual should not be auto-folded when manual fold/unfold exists:\n%s", manual)
	}
}

func TestPreservesAndNilGuardedAutoFold(t *testing.T) {
	// AVL-style nil-guarded predicate using `preserves` and `-auto-fold`:
	// replaces 4 lines of requires/ensures + manual unfold/fold with 1 `preserves` line.
	src := `package avlmini

type Node struct {
	size int
}

/*@
predicate Mem(n *Node) {
  owns(n.size) && n.size >= 1
}
@*/

// @ preserves n != nil ==> reads(Mem(n))
// @ ensures   n == nil ==> res == 0
func (n *Node) Size() (res int) {
	if n == nil {
		return 0
	}
	return n.size
}
`
	p := filepath.Join(t.TempDir(), "avlmini.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	autoFold = true
	defer func() { autoFold = false }()
	vpr, tr, err := translatePackage([]string{p}, false)
	if err != nil || len(tr.errs) > 0 {
		t.Fatalf("translate: %v %v", err, tr.errs)
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Fatalf("selfCheck failed: %v\n%s", faults, vpr)
	}
	sz := methodHeadOf(vpr, "Node_Size")
	if !strings.Contains(sz, "requires (n != null ==> acc(Mem(n), 1/2))") ||
		!strings.Contains(sz, "ensures  (n != null ==> acc(Mem(n), 1/2))") {
		t.Errorf("preserves did not expand into requires+ensures:\n%s", sz)
	}
	if !strings.Contains(sz, "if (n != null) { unfold acc(Mem(n), 1/2) } // auto-fold") ||
		!strings.Contains(sz, "if (n != null) { fold acc(Mem(n), 1/2) } // auto-fold") {
		t.Errorf("nil-guarded auto-fold missing in Node_Size:\n%s", sz)
	}
}

func TestInferUnannotatedHelper(t *testing.T) {
	src := `package vault

type Vault struct {
	total int
}

// Unannotated private helper called by an annotated entry.
func add(v *Vault, n int) {
	v.total = v.total + n
}

// @ requires n >= 0
// @ ensures  v.total == old(v.total) + n
func Deposit(v *Vault, n int) {
	add(v, n)
}

// Standalone unannotated function with no annotated caller stays uninferred.
func untouched(v *Vault) {
	v.total = 0
}
`
	p := filepath.Join(t.TempDir(), "vault.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{p}, false)
	if err != nil || len(tr.errs) > 0 {
		t.Fatalf("translate: %v %v", err, tr.errs)
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Fatalf("selfCheck failed: %v\n%s", faults, vpr)
	}
	if !strings.Contains(methodHeadOf(vpr, "add"), "requires acc(v.Vault_total)") {
		t.Errorf("private helper add did not infer acc(v.Vault_total):\n%s", methodHeadOf(vpr, "add"))
	}
	if !strings.Contains(methodHeadOf(vpr, "Deposit"), "requires acc(v.Vault_total)") {
		t.Errorf("Deposit did not infer acc(v.Vault_total):\n%s", methodHeadOf(vpr, "Deposit"))
	}
	if strings.Contains(methodHeadOf(vpr, "untouched"), "requires acc(v.Vault_total)") {
		t.Errorf("standalone unannotated untouched should remain uninferred:\n%s", methodHeadOf(vpr, "untouched"))
	}
}

func TestPreservesWholePredicateNoDoubleGrant(t *testing.T) {
	src := `package vault

type Vault struct {
	balance int
}

/*@
predicate Valid(v *Vault) {
	owns(v.balance) && v.balance >= 0
}
*/

// @ preserves v != nil ==> Valid(v)
// @ requires amount > 0 && amount <= 1000000000
// @ requires v != nil ==> (unfolding Valid(v) in v.balance) <= 1000000000
// @ ensures  v != nil ==> result == old(unfolding Valid(v) in v.balance) + amount
func Deposit(v *Vault, amount int) int {
	if v == nil {
		return 0
	}
	v.balance = v.balance + amount
	return v.balance
}
`
	prev := autoFold
	autoFold = true
	defer func() { autoFold = prev }()
	dir := t.TempDir()
	path := filepath.Join(dir, "vault.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translation errors (double-grant regression): %v", tr.errs)
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
	if !strings.Contains(vpr, "if (v != null) { unfold Valid(v) } // auto-fold") {
		t.Fatalf("expected nil-guarded auto-unfold in:\n%s", vpr)
	}
	if !strings.Contains(vpr, "if (v != null) { fold Valid(v) } // auto-fold") {
		t.Fatalf("expected nil-guarded auto-fold in:\n%s", vpr)
	}
}

func TestAutoFoldConstructorAndGlobalGuard(t *testing.T) {
	src := `package vault

type Vault struct {
	balance int64
}

/*@
predicate VaultMem(v *Vault) {
	owns(v.balance) && v.balance >= 0
}
*/

var globalVault *Vault

// @ invariant globalVault != nil ==> acc(VaultMem(globalVault))

// @ ensures result != nil && acc(VaultMem(result))
func NewVault() *Vault {
	return &Vault{balance: 0}
}

// @ requires amount >= 0
// @ requires globalVault != nil ==> (unfolding acc(VaultMem(globalVault), 1/2) in globalVault.balance <= 9223372036854775807 - amount)
func DepositGlobal(amount int64) {
	if globalVault == nil {
		return
	}
	globalVault.balance += amount
}
`
	prev := autoFold
	autoFold = true
	defer func() { autoFold = prev }()

	f := filepath.Join(t.TempDir(), "vault.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if refs := tr.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals: %v", refs)
	}
	if !strings.Contains(vpr, "fold VaultMem(res0) // auto-fold") {
		t.Errorf("expected constructor auto-fold for NewVault, got:\n%s", vpr)
	}
	if !strings.Contains(vpr, "if (globals().glob_globalVault != null) { unfold VaultMem(globals().glob_globalVault) } // auto-fold") {
		t.Errorf("expected global-guard auto-unfold for DepositGlobal, got:\n%s", vpr)
	}
	if !strings.Contains(vpr, "if (globals().glob_globalVault != null) { fold VaultMem(globals().glob_globalVault) } // auto-fold") {
		t.Errorf("expected global-guard auto-fold for DepositGlobal, got:\n%s", vpr)
	}
}

func TestSyntaxFreezeNoSpaceAutoUnfoldAndTypeInvFields(t *testing.T) {
	// 1) `//@` (no space) + auto-unfolding in contracts + `reads(NodeMem(n))`
	src := `package p

type Node struct {
	size int
}

/*@
predicate NodeMem(n *Node) {
	reads(n.size)
}
*/

//@ preserves n != nil ==> reads(NodeMem(n))
//@ ensures   n == nil ==> result == 0
//@ ensures   n != nil ==> result == n.size
func (n *Node) Size() int {
	if n == nil {
		return 0
	}
	return n.size
}
`
	prev := autoFold
	autoFold = true
	defer func() { autoFold = prev }()

	f := filepath.Join(t.TempDir(), "node.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if refs := tr.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals: %v", refs)
	}
	if !strings.Contains(vpr, "(unfolding acc(NodeMem(n), 1/2) in n.Node_size)") {
		t.Errorf("expected auto-unfolding in contract, got:\n%s", vpr)
	}
	if !strings.Contains(vpr, "if (n != null) { unfold acc(NodeMem(n), 1/2) } // auto-fold") {
		t.Errorf("expected auto-unfold in body, got:\n%s", vpr)
	}

	// 2) `//@raw` must still be caught by strict-ai
	rawFile := filepath.Join(t.TempDir(), "raw.gno")
	if err := os.WriteFile(rawFile, []byte("package p\n//@raw assume false\nfunc F() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if diags := checkStrictAI([]string{rawFile}, nil, false); len(diags) == 0 {
		t.Errorf("expected strict-ai to reject //@raw without space")
	}

	// 3) `// @ invariant T(x): E` auto-grants touched fields not mentioned in E
	invSrc := `package p

// @ invariant Proposal(p): p.yes >= 0
type Proposal struct {
	yes    int
	closed bool
}

// @ ensures result == p.closed
func (p *Proposal) IsClosed() bool {
	return p.closed
}
`
	invFile := filepath.Join(t.TempDir(), "prop.gno")
	if err := os.WriteFile(invFile, []byte(invSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr2, tr2, err := translatePackage([]string{invFile}, false)
	if err != nil {
		t.Fatalf("translate inv: %v", err)
	}
	if refs := tr2.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals: %v", refs)
	}
	if !strings.Contains(vpr2, "acc(p.Proposal_closed, 1/2)") {
		t.Errorf("expected auto-granted read permission for p.closed, got:\n%s", vpr2)
	}
}
