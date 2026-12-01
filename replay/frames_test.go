package main

import (
	"testing"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

func TestFrameClaims(t *testing.T) {
	const signer = "g1xp6j5kxgv5zl3qw5cw72s48cq3rdh6xpktupxf"
	router := "gno.land/r/gnoswap/router"
	raddr := string(gnolang.DerivePkgBech32Addr(router))
	root := hop{Callee: router, PrevAddr: signer, IsUserCall: true, IsUser: true}
	inner := hop{Callee: "gno.land/r/gnoswap/pool", CodeRealm: router + "/v1", PrevPath: router, PrevAddr: raddr, IsCode: true, Depth: 1}
	if why := modelClaim(root, nil, signer, false).agrees(root); why != "" {
		t.Fatalf("user root: %s", why)
	}
	// The claim follows the enclosing frame, not the code making the call.
	if why := modelClaim(inner, &root, signer, false).agrees(inner); why != "" {
		t.Fatalf("realm hop: %s", why)
	}
	if modelClaim(inner, &root, signer, true).agrees(inner) == "" {
		t.Fatal("-mutate: signer as Previous below the root agreed")
	}
	if modelClaim(inner, nil, signer, false).agrees(inner) == "" {
		t.Fatal("hop with no traced enclosing frame agreed")
	}
	bad := inner
	bad.IsUser = true
	if modelClaim(bad, &root, signer, false).agrees(bad) == "" {
		t.Fatal("IsUser true under a realm caller agreed")
	}
	if !isChain([]hop{root, inner}) || isChain([]hop{root}) {
		t.Fatal("isChain")
	}
}
