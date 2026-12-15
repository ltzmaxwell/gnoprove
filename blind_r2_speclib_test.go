package main

import (
	"strings"
	"testing"
)

func TestBlindR2_SpeclibSoundness(t *testing.T) {
	t.Run("coinsort_SortByBalance_requires_ownsAll_and_havocs_elems", func(t *testing.T) {
		src := `// @ use "coinsort/sort"
package p
import (
	"chain"
	"gno.land/p/leon/coinsort/v0"
)
func F() {
	cz := chain.Coins{chain.NewCoin("bbb", 100), chain.NewCoin("aaa", 10)}
	coinsort.SortByBalance(cz)
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "method coinsort_SortByBalance(")
		if idx < 0 {
			t.Fatalf("coinsort_SortByBalance not emitted")
		}
		decl := vpr[idx:]
		if end := strings.Index(decl, "\n\n"); end >= 0 {
			decl = decl[:end]
		}
		if !strings.Contains(decl, "slice_arr") || !strings.Contains(decl, "elem_") {
			t.Errorf("coinsort.SortByBalance must require/ensure ownsAll(coins), got:\n%s", decl)
		}
	})

	t.Run("banker_originSpent_requires_Bank_and_NewBanker_no_reset", func(t *testing.T) {
		src := `package p
import (
	"chain"
	"chain/banker"
)
func F(cur realm, to address, amt chain.Coins) {
	_ = banker.NewBanker(banker.BankerTypeOriginSend, cur)
	_ = to
	_ = amt
}
`
		vpr, _ := translateR2(t, src)
		idx := strings.Index(vpr, "function originSpent(")
		if idx < 0 {
			t.Fatalf("originSpent not emitted")
		}
		fnDecl := vpr[idx:]
		if end := strings.Index(fnDecl, "\n\n"); end >= 0 {
			fnDecl = fnDecl[:end]
		}
		if !strings.Contains(fnDecl, "requires acc(Bank(), wildcard)") {
			t.Errorf("originSpent must depend on acc(Bank(), wildcard) so SendCoins does not contradict itself:\n%s", fnDecl)
		}
		nbIdx := strings.Index(vpr, "method banker_NewBanker(")
		if nbIdx < 0 {
			t.Fatalf("banker_NewBanker not emitted")
		}
		nbDecl := vpr[nbIdx:]
		if end := strings.Index(nbDecl, "\n\n"); end >= 0 {
			nbDecl = nbDecl[:end]
		}
		if strings.Contains(nbDecl, "originSpent(") {
			t.Errorf("banker.NewBanker must NOT reset originSpent(d) == 0:\n%s", nbDecl)
		}
	})

	t.Run("strings_Builder_Len_String_not_pure", func(t *testing.T) {
		src := `package p
import "strings"
func F() (int, string) {
	var b strings.Builder
	b.WriteString("hi")
	return b.Len(), b.String()
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if strings.Contains(vpr, "function strings_Builder_Len(") || strings.Contains(vpr, "function strings_Builder_String(") {
			t.Errorf("strings.Builder.Len/String must be methods, not pure functions without heap perms")
		}
		if !strings.Contains(vpr, "method strings_Builder_Len(") || !strings.Contains(vpr, "method strings_Builder_String(") {
			t.Errorf("expected method declarations for strings_Builder_Len and strings_Builder_String")
		}
	})

	t.Run("bytes_Buffer_Len_String_not_pure", func(t *testing.T) {
		src := `package p
import "bytes"
func F() (int, string) {
	b := bytes.NewBufferString("hi")
	b.WriteString("!")
	return b.Len(), b.String()
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if strings.Contains(vpr, "function bytes_Buffer_Len(") || strings.Contains(vpr, "function bytes_Buffer_String(") {
			t.Errorf("bytes.Buffer.Len/String must be methods, not pure functions without heap perms")
		}
		if !strings.Contains(vpr, "method bytes_Buffer_Len(") || !strings.Contains(vpr, "method bytes_Buffer_String(") {
			t.Errorf("expected method declarations for bytes_Buffer_Len and bytes_Buffer_String")
		}
	})

	t.Run("chain_Coins_String_IsZero_not_pure_and_elem_write_refused_with_AmountOf", func(t *testing.T) {
		src := `// @ use "chain/origsend"
package p
import "chain"
func F() bool {
	cz := chain.Coins{chain.NewCoin("ugnot", 10)}
	a := cz.AmountOf("ugnot")
	s := cz.String()
	cz[0] = chain.NewCoin("ugnot", 999)
	return a == cz.AmountOf("ugnot") && s == cz.String()
}
`
		vpr, tr := translateR2(t, src)
		if strings.Contains(vpr, "function chain_Coins_String(") || strings.Contains(vpr, "function chain_Coins_IsZero(") {
			t.Errorf("chain.Coins.String/IsZero must be methods, not pure functions without heap perms")
		}
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "chain.Coins") {
			t.Errorf("expected refusal when mutating element of chain.Coins under pure AmountOf, got refusals=%q", joined)
		}
	})

	t.Run("grc20_teller_TotalSupply_not_pure", func(t *testing.T) {
		src := `// @ use "grc20/teller"
package p
import (
	"gno.land/p/nt/grc20/v0"
	"gno.land/p/nt/seqid/v0"
)
func F(cur realm, u address) bool {
	tok, led := grc20.NewToken("Test", "TST", 6, seqid.ID(1), cur)
	a := tok.TotalSupply()
	_ = led.Mint(u, 100)
	b := tok.TotalSupply()
	return a == b
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if strings.Contains(vpr, "function grc20_Token_TotalSupply(") {
			t.Errorf("grc20/teller TotalSupply must be a method, not a pure function without Ledger permission")
		}
		if !strings.Contains(vpr, "method grc20_Token_TotalSupply(") {
			t.Errorf("expected method grc20_Token_TotalSupply in emitted Viper")
		}
	})

	t.Run("uint256_aliasing_guards_frame_clauses", func(t *testing.T) {
		src := `// @ use "uint256/uint256"
package p
import "gno.land/p/onbloc/uint256/v0"
func F(z, x, y *uint256.Uint) {
	z.Add(x, y)
}
`
		vpr, _ := translateR2(t, src)
		idx := strings.Index(vpr, "method uint256_Uint_Add(")
		if idx < 0 {
			t.Fatalf("uint256_Uint_Add not emitted")
		}
		decl := vpr[idx:]
		if end := strings.Index(decl, "\n\n"); end >= 0 {
			decl = decl[:end]
		}
		if !strings.Contains(decl, "z != x ==>") || !strings.Contains(decl, "z != y ==>") {
			t.Errorf("uint256.Uint.Add must guard operand frame with z != x ==> and z != y ==>:\n%s", decl)
		}
	})
}
