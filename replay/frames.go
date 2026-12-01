package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/gnolang/gno/gno.land/pkg/sdk/vm"
	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	"github.com/gnolang/gno/tm2/pkg/std"
)

// T57: the std/realm frame model against the frames the VM minted. Each
// crossing call (a hop) is traced by the -tags frames overlay build.

// hop mirrors gnolang.FrameHop of the overlay, so this file builds without it.
type hop struct {
	Callee, Func, CallSite, CodeRealm string
	ViaCross                          bool
	CurAddr, PrevAddr, PrevPath       string
	PrevNilPrev                       bool
	IsCode, IsUserCall, IsUserRun     bool
	IsUser                            bool
	Depth                             int
}

// claim is what std/realm says the callee's cur.Previous() is at a hop: the
// caller's own cur (cross hands it over), i.e. the frame the enclosing hop
// minted; at the tx root the user, or the MsgRun package of the signer.
type claim struct {
	from        string // the realm whose frame calls, or "user" for a MsgCall root
	path, addr  string // Previous().PkgPath(), Previous().Address() == callerOf(cur)
	isCode      bool   // IsCode == (PkgPath != "")
	isUserCall  bool   // IsUserCall == (PkgPath == "")
	userIsUnion bool   // IsUser == IsUserCall || IsUserRun (always claimed)
}

// modelClaim derives the claim from the tx (its signer) and the callee of
// the enclosing hop (encl, nil at depth 0), never from the traced prev.
// -mutate claims the signer is Previous at every hop below the root.
func modelClaim(h hop, encl *hop, signer string, mutate bool) claim {
	c := claim{userIsUnion: true}
	switch {
	case encl != nil:
		c.from, c.path, c.addr = encl.Callee, encl.Callee, string(gnolang.DerivePkgBech32Addr(encl.Callee))
	case h.Depth > 0:
		c.from, c.path, c.addr = "untraced", "untraced", "untraced"
	case gnolang.IsEphemeralPath(h.CodeRealm):
		c.from, c.path, c.addr = h.CodeRealm, "gno.land/e/"+signer+"/run", signer
	default:
		c.from, c.path, c.addr = "user", "", signer
	}
	if mutate && h.Depth > 0 {
		c.addr = signer
	}
	c.isCode, c.isUserCall = c.path != "", c.path == ""
	return c
}

func (c claim) String() string {
	return fmt.Sprintf("Previous=(%q,%s) IsCode=%v IsUserCall=%v IsUser=IsUserCall||IsUserRun", c.path, short(c.addr), c.isCode, c.isUserCall)
}

func vmFact(h hop) string {
	return fmt.Sprintf("Previous=(%q,%s) IsCode=%v IsUserCall=%v IsUserRun=%v IsUser=%v", h.PrevPath, short(h.PrevAddr), h.IsCode, h.IsUserCall, h.IsUserRun, h.IsUser)
}

// agrees names the first claim the VM fact contradicts, or "".
func (c claim) agrees(h hop) string {
	switch {
	case h.PrevPath != c.path:
		return fmt.Sprintf("Previous().PkgPath() claimed %q, vm %q", c.path, h.PrevPath)
	case h.PrevAddr != c.addr:
		return fmt.Sprintf("Previous().Address() claimed %s, vm %s", c.addr, h.PrevAddr)
	case h.IsCode != c.isCode:
		return fmt.Sprintf("IsCode claimed %v, vm %v", c.isCode, h.IsCode)
	case h.IsUserCall != c.isUserCall:
		return fmt.Sprintf("IsUserCall claimed %v, vm %v", c.isUserCall, h.IsUserCall)
	case h.IsUser != (h.IsUserCall || h.IsUserRun):
		return fmt.Sprintf("IsUser claimed IsUserCall||IsUserRun=%v, vm %v", h.IsUserCall || h.IsUserRun, h.IsUser)
	}
	return ""
}

func short(a string) string {
	if len(a) > 12 {
		return a[:8] + ".." + a[len(a)-4:]
	}
	if a == "" {
		return `""`
	}
	return a
}

// isChain: some hop crosses from one realm's frame into another realm.
func isChain(hops []hop) bool {
	for _, h := range hops {
		if h.Depth > 0 {
			return true
		}
	}
	return false
}

func funcName(h hop) string {
	if h.Func == "" {
		return "(func literal)"
	}
	return h.Func
}

func signerOf(tx std.Tx) string {
	for _, m := range tx.Msgs {
		switch m := m.(type) {
		case vm.MsgCall:
			return m.Caller.String()
		case vm.MsgRun:
			return m.Caller.String()
		}
	}
	return ""
}

func fromName(c claim) string {
	if c.from == "user" {
		return "user"
	}
	return strings.TrimPrefix(c.from, "gno.land/")
}

// framesReport prints the hops of every chain in the slice and the verdict.
func framesReport(rows []row, outs []outcome, hops map[int][]hop, realm string, from, to int64, mutate bool) {
	chains, nhops, viaCross, outward, proxied := 0, 0, 0, 0, 0
	moved := 0
	intoRealm := map[string]int{} // every slice hop into realm, by caller kind
	first := ""
	kinds := map[string]int{}
	for i, r := range rows {
		h := r.Result.Height
		if h < from || h > to {
			continue
		}
		for _, x := range hops[i] {
			if x.Callee == realm {
				intoRealm[map[bool]string{true: "from a realm frame", false: "at the tx root"}[x.Depth > 0]]++
			}
		}
		if !isChain(hops[i]) {
			continue
		}
		chains++
		if outs[i].movedBy > directTransfers(r.Tx.Tx, realm) {
			moved++
		}
		_, what, _ := entry(r.Tx.Tx)
		res := "success"
		if !outs[i].ok {
			res = "failed(" + firstLine(outs[i].err) + ")"
		}
		signer := signerOf(r.Tx.Tx)
		fmt.Printf("chain %d %s signer=%s %s hops=%d\n", h, what, signer, res, len(hops[i]))
		var stack []hop // stack[d]: the live hop at depth d
		for _, x := range hops[i] {
			var encl *hop
			if x.Depth > 0 && x.Depth <= len(stack) {
				encl = &stack[x.Depth-1]
			}
			if x.Depth <= len(stack) {
				stack = append(stack[:x.Depth], x)
			}
			nhops++
			if x.ViaCross {
				viaCross++
			}
			if x.CodeRealm == realm {
				outward++
			}
			c := modelClaim(x, encl, signer, mutate)
			if encl != nil && x.CodeRealm != encl.Callee {
				proxied++ // the calling code is not in the realm whose frame it runs under
			}
			verdict := "ok"
			if why := c.agrees(x); why != "" {
				verdict = "DISAGREE"
				if first == "" {
					first = fmt.Sprintf("disagreement at height %d: %s -> %s %s %s; vm %s", h, fromName(c), strings.TrimPrefix(x.Callee, "gno.land/"), funcName(x), c, vmFact(x)) + " (" + why + ")"
				}
			}
			kind := "user->realm"
			if x.Depth > 0 {
				kind = "realm->realm"
			} else if gnolang.IsEphemeralPath(x.CodeRealm) {
				kind = "run->realm"
			}
			kinds[kind]++
			fmt.Printf("hop %d %s -> %s %s model=%s vm=%s %s\n", h, fromName(c), strings.TrimPrefix(x.Callee, "gno.land/"), funcName(x), c, vmFact(x), verdict)
		}
	}
	fmt.Printf("hops: %d (user->realm %d, run->realm %d, realm->realm %d); prev from the cross argument (not the .origin walk) %d; code not in its frame's realm %d\n",
		nhops, kinds["user->realm"], kinds["run->realm"], kinds["realm->realm"], viaCross, proxied)
	fmt.Printf("hops into %s in the slice: %d at the tx root, %d from a realm frame; hops out of %s: %d\n",
		realm, intoRealm["at the tx root"], intoRealm["from a realm frame"], realm, outward)
	fmt.Printf("chains moving %s tokens without crossing into it (T55's direction): %d\n", realm, moved)
	fmt.Printf("chains: %d\n", chains)
	if first != "" {
		fmt.Println(first)
	} else if chains > 0 {
		fmt.Printf("no disagreement over %d chains\n", chains)
	}
}

func frames(gnoroot, genesis, archive, realm, probe, nodeDir, gasMode string, from, to int64, allBal, mutate bool) error {
	hops := map[int][]hop{}
	var pending []hop
	total := 0
	defer func() { fmt.Fprintf(os.Stderr, "frames: %d hops traced\n", total) }()
	if err := installFrameTrace(func(h hop) { total++; pending = append(pending, h) }); err != nil {
		return err
	}
	if mutate {
		fmt.Println("mutated: claim Previous().Address() == tx signer at every hop below the root")
	}
	hk := hooks{
		tx: func(kind string, i int) {
			if kind == "hist" && len(pending) > 0 {
				hops[i] = pending
			}
			pending = nil
		},
		report: func(rows []row, outs []outcome) error {
			framesReport(rows, outs, hops, realm, from, to, mutate)
			return nil
		},
	}
	return runWith(gnoroot, genesis, archive, realm, probe, nodeDir, gasMode, from, to, allBal, hk)
}
