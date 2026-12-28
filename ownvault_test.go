package main

import (
	"strings"
	"testing"
)

// TestInvariantOverTransactionRefused: an invariant is taken to hold from one
// transaction to the next, and the block height or the coins sent do not.
func TestInvariantOverTransactionRefused(t *testing.T) {
	for _, c := range []struct {
		bad       bool
		inv, decl string
	}{
		{true, `// @ invariant last == 0 || last == runtime.ChainHeight()`, ""},
		{true, `// @ invariant last <= runtime.ChainHeight()`, ""},
		{true, `// @ invariant last == h()`, "// @ pure\nfunc h() int64 { return runtime.ChainHeight() }"},
		{true, `// @ invariant T(x): x.at == runtime.ChainHeight()`, ""},
		{true, `// @ invariant last == unsafe.OriginSend().AmountOf("ugnot")`, ""},
		{true, "/*@\npure func hh() int { runtime.ChainHeight() }\n@*/\n// @ invariant last == hh()", ""},
		{false, `// @ invariant id == "" || id == runtime.ChainID()`, ""},
		{false, `// @ invariant last >= 0`, ""},
	} {
		_, errs := translateSrc(t, "// PKGPATH: gno.land/r/demo/k\npackage k\n\nimport (\n\t\"chain/runtime\"\n\t\"chain/runtime/unsafe\"\n)\n\n// @ use \"chain/runtime\"\n// @ use \"chain/origsend\"\n"+c.inv+
			"\n\nvar _ = unsafe.OriginSend\nvar _ = runtime.ChainHeight\nvar last int64\nvar id string\n\ntype T struct{ at int64 }\n\n"+c.decl+"\n\nfunc Get(x *T) bool { return last == 0 }\n")
		if got := strings.Contains(strings.Join(errs, "\n"), "transaction"); got != c.bad {
			t.Errorf("%s: refused %v, want %v: %v", c.inv, got, c.bad, errs)
		}
	}
}

// TestInvariantOverBalance: anyone may send coins to a realm and only its own
// banker takes them away, so a lower bound on its balance lasts, if no banker
// and no cur leaves the package.
func TestInvariantOverBalance(t *testing.T) {
	const head = `// PKGPATH: gno.land/r/demo/k
package k

import (
	"chain"
	"chain/banker"
	"gno.land/p/nt/avl/v0"
)

// @ use "chain/banker"

// @ invariant owns(Bank()) && INV
var (
	vault address
	who   address
	owed  int64
	tree  avl.Tree
	_     = chain.Coins{}
)

func init(cur realm) { vault = cur.Address() }

DECL
`
	for _, c := range []struct {
		bad       bool
		inv, decl string
	}{
		{false, `owed <= ugnot(vault)`, ""},
		{false, `ugnot(vault) >= owed`, `func Pay(cur realm) { b := banker.NewBanker(banker.BankerTypeRealmSend, cur); b.SendCoins(vault, who, chain.Coins{{"ugnot", 1}}) }`},
		{false, `ugnot(vault) >= 0`, ""},
		{false, `owed < ugnot(vault)`, `func help(_ int, rlm realm) {}
func A(cur realm) { help(0, cur) }`},
		{true, `owed <= ugnot(who)`, `func SetWho(cur realm, a address) { who = a }`},
		{true, `owed <= ugnot(vault)`, `func Set(cur realm, a address) { vault = a }`},
		{true, `owed == ugnot(vault)`, ""},
		{true, `ugnot(vault) <= owed`, ""},
		{true, `owed <= coinTotal("ugnot")`, ""},
		{true, `owed <= coinbal(vault, "x")`, ""},
		{true, `ugnot(vault) <= ugnot(vault)`, ""},
		{true, `owed + ugnot(vault) >= 0`, ""},
		{true, `(owed == 0 || owed <= ugnot(vault))`, ""},
		{true, `owed <= ugnot(vault)`, `func Give(cur realm) banker.Banker { return banker.NewBanker(banker.BankerTypeRealmSend, cur) }`},
		{true, `owed <= ugnot(vault)`, `var keep banker.Banker
func Keep(cur realm) { keep = banker.NewBanker(banker.BankerTypeRealmSend, cur) }`},
		{true, `owed <= ugnot(vault)`, `func Lend(cur realm, f func(banker.Banker)) { b := banker.NewBanker(banker.BankerTypeRealmSend, cur); f(b) }`},
		{true, `owed <= ugnot(vault)`, `func Lend(cur realm, f func(int, realm)) { f(0, cur) }`},
		{true, `owed <= ugnot(vault)`, `func Lend(cur realm) { c := cur; _ = c }`},
		{true, `owed <= ugnot(vault)`, `func Lend(cur realm) { tree.Set("a", banker.NewBanker(banker.BankerTypeRealmSend, cur)) }`},
		{true, `owed <= ugnot(vault)`, `func Lend(cur realm) any { return any(cur) }`},
		{true, `owed <= ugnot(vault)`, `func Lend(cur realm) func() realm { return func() realm { return cur } }`},
	} {
		_, errs := translateSrc(t, strings.NewReplacer("INV", c.inv, "DECL", c.decl).Replace(head))
		if got := strings.Contains(strings.Join(errs, "\n"), "transaction"); got != c.bad {
			t.Errorf("%s with %s: refused %v, want %v: %v", c.inv, c.decl, got, c.bad, errs)
		}
	}
}
