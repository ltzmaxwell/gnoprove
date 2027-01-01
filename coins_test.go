package main

import (
	"strings"
	"testing"
)

// TestCoinsHandedAwayRefused: AmountOf is read off the coins' slice, not its
// elements, so a call that may rewrite an element is refused.
func TestCoinsHandedAwayRefused(t *testing.T) {
	const head = `// PKGPATH: gno.land/r/demo/k
package k

import (
	"chain"
	"chain/runtime/unsafe"

	"gno.land/p/demo/hold"
)

// @ use "chain/origsend"

type H struct{ c chain.Coins }
type I interface{ Do() }

var saved chain.Coins
var _ = hold.Clear

func run(cb func())            { cb() }
func pay(c chain.Coins) int    { return len(c) }
func keep(c chain.Coins)       { saved = c }
func sent() chain.Coins        { return unsafe.OriginSend() }
func stored() chain.Coins      { return saved }
func either(b bool) chain.Coins {
	if b {
		return saved
	}
	return unsafe.OriginSend()
}

`
	const lib = "package hold\n\nimport \"chain\"\n\nfunc Clear(c chain.Coins) { c[0].Amount = 0 }\n"
	for name, c := range map[string]struct {
		params, before, call, read string
		bad                        bool
	}{
		"library":                   {"c chain.Coins", "", "hold.Clear(c)", "c", true},
		"library, new name":         {"c chain.Coins", "x := c", "hold.Clear(x)", "c", true},
		"callback given it":         {"c chain.Coins, cb func(chain.Coins)", "", "cb(c)", "c", true},
		"callback":                  {"c chain.Coins, cb func()", "", "cb()", "c", true},
		"callback, deferred":        {"c chain.Coins, cb func()", "", "defer cb()", "c", true},
		"through a helper":          {"c chain.Coins, cb func()", "", "run(cb)", "c", true},
		"interface":                 {"c chain.Coins, i I", "", "i.Do()", "c", true},
		"in a struct":               {"h H, cb func()", "", "cb()", "h.c", true},
		"in a pointer":              {"h *H, cb func()", "", "cb()", "h.c", true},
		"package variable":          {"cb func()", "", "cb()", "saved", true},
		"sent coins given":          {"cb func(chain.Coins)", "o := unsafe.OriginSend()", "cb(o)", "o", true},
		"sent coins":                {"cb func()", "", "cb()", "unsafe.OriginSend()", false},
		"sent coins, kept":          {"cb func()", "o := unsafe.OriginSend()", "cb()", "o", false},
		"made here":                 {"cb func()", "o := chain.Coins{{\"ugnot\", 1}}", "cb()", "o", false},
		"only measured":             {"c chain.Coins", "", "_ = len(c)", "c", false},
		"own keeper":                {"c chain.Coins", "", "keep(c)", "c", false},
		"own keeper, then callback": {"cb func()", "o := chain.Coins{{\"ugnot\", 1}}\n\tkeep(o)", "cb()", "saved", true},
		"own sent coins":            {"cb func()", "o := sent()", "cb()", "o", false},
		"own stored coins":          {"cb func()", "o := stored()", "cb()", "o", true},
		"own either coins":          {"cb func()", "o := either(true)", "cb()", "o", true},
		"own reader":                {"c chain.Coins", "", "_ = pay(c)", "c", false},
	} {
		src := head + "// @ ensures result\nfunc F(" + c.params + ") bool {\n\t" + c.before + "\n\ta := " + c.read + ".AmountOf(\"ugnot\")\n\t" + c.call + "\n\treturn " + c.read + ".AmountOf(\"ugnot\") == a\n}\n"
		_, tr := runTempRealms(t, map[string]string{"k.gno": src, "p/gno.land/p/demo/hold/hold.gno": lib,
			"p/gno.land/p/demo/hold/gnomod.toml": "module = \"gno.land/p/demo/hold\"\ngno = \"0.9\"\n"}, "k.gno")
		why := strings.Join(tr.refusals(), "\n")
		if got := strings.Contains(why, "the coins in"); got != c.bad {
			t.Errorf("%s: refused %v, want %v: %s", name, got, c.bad, why)
		}
	}
}

// TestCoinsBehindAnInterface: coins kept in an any are coins still, for the
// library or the caller's function that may change them.
func TestCoinsBehindAnInterface(t *testing.T) {
	const lib = "package num\n\nimport \"chain\"\n\ntype H struct{ V any }\n\nfunc (h H) Bump() { h.V.(chain.Coins)[0].Amount = 7 }\n"
	const top = `// PKGPATH: gno.land/r/demo/w
package w

import (
	"chain"

	"gno.land/p/demo/num"
)

// @ use "chain/origsend"

var keep any

func Get() any { return keep }

var _ num.H

func F(cur realm, f func()) (int64, int64) {
	c := chain.Coins{chain.NewCoin("ugnot", 5)}
	x := c.AmountOf("ugnot")
	CALL
	y := c.AmountOf("ugnot")
	return x, y
}
`
	for call, bad := range map[string]bool{"num.H{c}.Bump()": true, "keep = c\n\tf()": true, "num.H{1}.Bump()": false, "keep = 1\n\tf()": false} {
		_, tr := runTempRealms(t, map[string]string{
			"p/gno.land/p/demo/num/gnomod.toml": "module = \"gno.land/p/demo/num\"\ngno = \"0.9\"\n",
			"p/gno.land/p/demo/num/num.gno":     lib,
			"w.gno":                             strings.Replace(top, "CALL", call, 1),
		}, "w.gno")
		if errs := strings.Join(tr.errs, "\n"); strings.Contains(errs, "read off the slice") != bad || !bad && errs != "" {
			t.Errorf("%s: refused must be %v\n%s", call, bad, errs)
		}
	}
}

// TestCoinsSentToTheBank: the chain's own banker keeps no coins it is sent; a
// second holder still counts.
func TestCoinsSentToTheBank(t *testing.T) {
	const top = `// PKGPATH: gno.land/r/demo/w
package w

import (
	"chain"
	"chain/banker"
)

var keep any

func Get() any { return keep }

func F(cur realm, f func()) (int64, int64) {
	c := chain.Coins{{"ugnot", 5}}
	x := c.AmountOf("ugnot")
	KEEP
	banker.NewBanker(banker.BankerTypeRealmSend, cur).SendCoins(cur.Address(), "y", c)
	f()
	y := c.AmountOf("ugnot")
	return x, y
}
`
	for before, bad := range map[string]bool{"": false, "keep = c": true, "keep = &c[0]": true, "defer func() { keep = c }()": true} {
		_, tr := runTempRealms(t, map[string]string{"w.gno": strings.Replace(top, "KEEP", before, 1)}, "w.gno")
		if errs := strings.Join(tr.errs, "\n"); (errs != "") != bad {
			t.Errorf("%q: refused must be %v\n%s", before, bad, errs)
		}
	}
}
