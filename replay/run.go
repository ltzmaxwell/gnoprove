package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gnolang/gno/gno.land/pkg/gnoland"
	"github.com/gnolang/gno/gno.land/pkg/sdk/vm"
	"github.com/gnolang/gno/gnovm/stdlibs/chain"
	"github.com/gnolang/gno/tm2/pkg/amino"
	abci "github.com/gnolang/gno/tm2/pkg/bft/abci/types"
	"github.com/gnolang/gno/tm2/pkg/bft/rpc/client"
	bft "github.com/gnolang/gno/tm2/pkg/bft/types"
	"github.com/gnolang/gno/tm2/pkg/crypto/secp256k1"
	"github.com/gnolang/gno/tm2/pkg/db/memdb"
	"github.com/gnolang/gno/tm2/pkg/sdk"
	"github.com/gnolang/gno/tm2/pkg/std"

	tmcfg "github.com/gnolang/gno/tm2/pkg/bft/config"
)

const localChainID = "gnoland-replay-1"

// probeKey signs the state probes, a fresh account mainnet never saw.
var probeKey = secp256k1.GenPrivKeySecp256k1([]byte("t55 replay probe"))

type row struct {
	Tx     gnoland.TxWithMetadata
	Result Result
}

// slot says what a genesis tx is: mainnet genesis, history, or a probe.
type slot struct {
	kind string // "genesis", "hist", "before", "after"
	row  int
}

var addrRe = regexp.MustCompile(`g1[02-9ac-hj-np-z]{38}`)

func loadRows(path string) ([]row, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rows []row
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<20), 64<<20)
	for sc.Scan() {
		var raw struct {
			Tx     json.RawMessage `json:"tx"`
			Result Result          `json:"result"`
		}
		if err := json.Unmarshal(sc.Bytes(), &raw); err != nil {
			return nil, err
		}
		var r row
		if err := amino.UnmarshalJSON(raw.Tx, &r.Tx); err != nil {
			return nil, err
		}
		r.Result = raw.Result
		rows = append(rows, r)
	}
	return rows, sc.Err()
}

// realmCall names the realm function a tx calls directly, if it does.
func realmCall(tx std.Tx, realm string) (caller, fn string, n int) {
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(realm[strings.LastIndex(realm, "/")+1:]) + `\.([A-Z][A-Za-z0-9_]*)\(`)
	for _, m := range tx.Msgs {
		switch m := m.(type) {
		case vm.MsgCall:
			if m.PkgPath == realm {
				if fn == "" {
					caller, fn = m.Caller.String(), m.Func
				}
				n++
			}
		case vm.MsgRun:
			for _, f := range m.Package.Files {
				if strings.Contains(f.Body, `"`+realm+`"`) {
					if fn == "" {
						caller, fn = m.Caller.String(), "main"
						if s := re.FindStringSubmatch(f.Body); s != nil {
							fn = s[1]
						}
					}
					n++
				}
			}
		}
	}
	return
}

// entry names the first VM entry point of a tx, for cross-realm lines.
func entry(tx std.Tx) (caller, what string, ok bool) {
	for _, m := range tx.Msgs {
		switch m := m.(type) {
		case vm.MsgCall:
			return m.Caller.String(), m.PkgPath + "." + m.Func, true
		case vm.MsgRun:
			return m.Caller.String(), "MsgRun.main", true
		}
	}
	if len(tx.Msgs) > 0 {
		return "", tx.Msgs[0].Route() + "." + tx.Msgs[0].Type(), false
	}
	return "", "", false
}

// probeTx is a genesis MsgRun that prints the realm's state: a digest of
// Render("") and each expr of probe, with $CALLER and $ARG filled in.
func probeTx(realm, probe, caller, arg string, atoms []string) gnoland.TxWithMetadata {
	name := realm[strings.LastIndex(realm, "/")+1:]
	var extra strings.Builder
	for _, a := range atoms {
		fmt.Fprintf(&extra, "\tprintln(%q, %s)\n", atomMark+a+" =", a)
	}
	for _, e := range strings.Split(probe, ";") {
		if e = strings.TrimSpace(e); e == "" {
			continue
		}
		e = strings.NewReplacer("$CALLER", caller, "$ARG", arg).Replace(e)
		fmt.Fprintf(&extra, "\tprintln(%q, %s)\n", e+":", e)
	}
	// A crossing Render (r/gov/dao's) is called from a crossing main.
	mainSig, render := "main()", name+".Render(\"\")"
	if renderCur[realm] {
		mainSig, render = "main(cur realm)", name+".Render(cross(cur), \"\")"
	}
	body := fmt.Sprintf(`package main

import (
	"crypto/sha256"
	"encoding/hex"

	%q
)

func %s {
	s := %s
	h := sha256.Sum256([]byte(s))
	println("Render(\"\"):", len(s), "bytes sha256:"+hex.EncodeToString(h[:6]))
%s}
`, realm, mainSig, render, extra.String())
	msg := vm.NewMsgRun(probeKey.PubKey().Address(), nil, []*std.MemFile{{Name: "main.gno", Body: body}})
	return gnoland.TxWithMetadata{Tx: std.Tx{
		Msgs:       []std.Msg{msg},
		Fee:        std.NewFee(100_000_000, std.NewCoin("ugnot", 100_000)),
		Signatures: []std.Signature{{PubKey: probeKey.PubKey()}}, // unchecked: genesis sigs are skipped
	}}
}

func firstArg(tx std.Tx, realm string) string {
	for _, m := range tx.Msgs {
		if c, ok := m.(vm.MsgCall); ok && c.PkgPath == realm && len(c.Args) > 0 {
			return c.Args[0]
		}
	}
	return ""
}

// renderCur names the realms whose Render takes the caller's realm.
var (
	renderCur   = map[string]bool{}
	renderCurRe = regexp.MustCompile(`(?m)^func Render\(\w+ realm`)
)

// reaches tells, from the import graph of every deployed package, whether
// code in pkg can call into realm.
type importGraph map[string][]string

func (g importGraph) add(tx std.Tx) {
	for _, m := range tx.Msgs {
		if a, ok := m.(vm.MsgAddPackage); ok && a.Package != nil {
			for _, f := range a.Package.Files {
				if strings.HasSuffix(f.Name, ".gno") && !strings.HasSuffix(f.Name, "_test.gno") && !strings.HasSuffix(f.Name, "_filetest.gno") {
					for _, i := range importRe.FindAllStringSubmatch(f.Body, -1) {
						g[a.Package.Path] = append(g[a.Package.Path], i[1])
					}
					if renderCurRe.MatchString(f.Body) {
						renderCur[a.Package.Path] = true
					}
				}
			}
		}
	}
}

func (g importGraph) reaches(pkg, realm string) bool {
	seen := map[string]bool{}
	var walk func(string) bool
	walk = func(p string) bool {
		if p == realm {
			return true
		}
		if seen[p] {
			return false
		}
		seen[p] = true
		for _, q := range g[p] {
			if walk(q) {
				return true
			}
		}
		return false
	}
	return walk(pkg)
}

// chain names the first call in tx that enters another realm able to call
// into realm: the cross-realm path the brief asks to count.
func (g importGraph) chain(tx std.Tx, realm string) string {
	for _, m := range tx.Msgs {
		switch m := m.(type) {
		case vm.MsgCall:
			if m.PkgPath != realm && g.reaches(m.PkgPath, realm) {
				return m.PkgPath + "." + m.Func
			}
		case vm.MsgRun:
			imps := map[string]bool{}
			for _, f := range m.Package.Files {
				for _, i := range importRe.FindAllStringSubmatch(f.Body, -1) {
					imps[i[1]] = true
				}
			}
			for p := range imps {
				if p != realm && strings.HasPrefix(p, "gno.land/r/") && g.reaches(p, realm) {
					return "MsgRun via " + p
				}
			}
		}
	}
	return ""
}

func errString(res sdk.Result) string {
	if res.Error == nil {
		return ""
	}
	return res.Error.Error()
}

func freePort() int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// outcome is one history tx as the local node ran it, with its probes.
type outcome struct {
	done     bool
	ok       bool
	err, log string
	movedBy  int // realm-token transfers in the local events
	gas      int64

	before, after       string
	beforeRaw, afterRaw string // the probes' output, unflattened
}

// hooks let check reuse the replay: atoms adds probe reads per history row
// (before, after), and report replaces the T55 per-tx report.
type hooks struct {
	atoms  func(i int, r row) (before, after []string)
	report func(rows []row, outs []outcome) error
	tx     func(kind string, row int) // after each genesis tx, before its result is read
}

func run(gnoroot, genesisPath, annotated, realm, probe, nodeDir, gasMode string, from, to int64, allBalances bool) error {
	return runWith(gnoroot, genesisPath, annotated, realm, probe, nodeDir, gasMode, from, to, allBalances, hooks{})
}

func runWith(gnoroot, genesisPath, annotated, realm, probe, nodeDir, gasMode string, from, to int64, allBalances bool, hk hooks) error {
	raw, err := os.ReadFile(genesisPath)
	if err != nil {
		return err
	}
	var env struct {
		Result struct {
			Genesis json.RawMessage `json:"genesis"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	raw = nil
	var mainGen bft.GenesisDoc
	if err := amino.UnmarshalJSON(env.Result.Genesis, &mainGen); err != nil {
		return fmt.Errorf("mainnet genesis: %w", err)
	}
	env.Result.Genesis = nil
	state := mainGen.AppState.(gnoland.GnoGenesisState)
	rows, err := loadRows(annotated)
	if err != nil {
		return err
	}

	// Keep only balances of addresses the replayed txs or genesis txs name.
	if !allBalances {
		seen := map[string]bool{}
		for _, r := range rows {
			for _, a := range addrRe.FindAllString(string(amino.MustMarshalJSON(r.Tx)), -1) {
				seen[a] = true
			}
		}
		for _, v := range []any{state.Txs, state.Auth, state.Bank, state.VM} {
			for _, a := range addrRe.FindAllString(string(amino.MustMarshalJSON(v)), -1) {
				seen[a] = true
			}
		}
		kept := state.Balances[:0]
		for _, b := range state.Balances {
			if seen[b.Address.String()] {
				kept = append(kept, b)
			}
		}
		fmt.Printf("balances: kept %d of mainnet genesis (addresses named by txs or params)\n", len(kept))
		state.Balances = kept
	}

	graph := importGraph{}
	for _, t := range state.Txs {
		graph.add(t.Tx)
	}
	for _, r := range rows {
		graph.add(r.Tx.Tx)
	}

	var slots []slot
	txs := make([]gnoland.TxWithMetadata, 0, len(state.Txs)+3*len(rows))
	for range state.Txs {
		slots = append(slots, slot{"genesis", -1})
	}
	txs = append(txs, state.Txs...)
	for i, r := range rows {
		_, _, isVM := entry(r.Tx.Tx)
		probed := isVM && r.Result.Height >= from && r.Result.Height <= to
		pcaller, _, _ := entry(r.Tx.Tx)
		var pre, post []string
		if probed && hk.atoms != nil {
			pre, post = hk.atoms(i, r)
		}
		if probed {
			txs = append(txs, probeTx(realm, probe, pcaller, firstArg(r.Tx.Tx, realm), pre))
			slots = append(slots, slot{"before", i})
		}
		t := r.Tx
		t.Metadata.Failed = false // re-execute mainnet failures too
		txs = append(txs, t)
		slots = append(slots, slot{"hist", i})
		if probed {
			txs = append(txs, probeTx(realm, probe, pcaller, firstArg(r.Tx.Tx, realm), post))
			slots = append(slots, slot{"after", i})
		}
	}
	state.Txs = txs
	state.GasReplayMode = gasMode

	outs := make([]outcome, len(rows))
	genesisFailed := 0
	idx := 0
	handler := func(_ sdk.Context, _ std.Tx, res sdk.Result) {
		s := slots[idx]
		idx++
		if hk.tx != nil {
			hk.tx(s.kind, s.row)
		}
		switch s.kind {
		case "genesis":
			if res.IsErr() {
				genesisFailed++
			}
		case "hist":
			o := &outs[s.row]
			o.done, o.ok, o.err, o.log = true, res.IsOK(), errString(res), res.Log
			o.movedBy = tokenTransfers(res.Events, realm)
			o.gas = res.GasUsed
		case "before", "after":
			v := strings.Join(strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(res.Data)), "\n", " | ")), " ")
			if res.IsErr() {
				v = "probe failed: " + firstLine(errString(res)+" "+res.Log)
			}
			if s.kind == "before" {
				outs[s.row].before, outs[s.row].beforeRaw = v, string(res.Data)
			} else {
				outs[s.row].after, outs[s.row].afterRaw = v, string(res.Data)
			}
		}
	}

	pv := bft.NewMockPV()
	gen := &bft.GenesisDoc{
		GenesisTime:     mainGen.GenesisTime,
		ChainID:         localChainID,
		ConsensusParams: mainGen.ConsensusParams,
		Validators: []bft.GenesisValidator{{
			Address: pv.PubKey().Address(), PubKey: pv.PubKey(), Power: 10, Name: "replay",
		}},
		AppState: state,
	}
	os.RemoveAll(nodeDir)
	tmc := tmcfg.TestConfig().SetRootDir(nodeDir)
	tmc.Consensus.WALDisabled = true
	tmc.Consensus.CreateEmptyBlocks = true
	laddr := fmt.Sprintf("tcp://127.0.0.1:%d", freePort())
	tmc.RPC.ListenAddress = laddr
	tmc.P2P.ListenAddress = fmt.Sprintf("tcp://127.0.0.1:%d", freePort())
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	t0 := time.Now()
	n, err := gnoland.NewInMemoryNode(logger, &gnoland.InMemoryNodeConfig{
		PrivValidator:              pv,
		Genesis:                    gen,
		TMConfig:                   tmc,
		DB:                         memdb.NewMemDB(),
		SkipGenesisSigVerification: true,
		InitChainerConfig: gnoland.InitChainerConfig{
			GenesisTxResultHandler: handler,
			StdlibDir:              filepath.Join(gnoroot, "gnovm", "stdlibs"),
			CacheStdlibLoad:        true,
		},
	})
	if err != nil {
		return fmt.Errorf("local node: %w", err)
	}
	if err := n.Start(); err != nil {
		return err
	}
	defer n.Stop()
	select {
	case <-n.Ready():
	case <-time.After(5 * time.Minute):
		return fmt.Errorf("local node did not produce a block")
	}
	fmt.Printf("local node: %s chain-id: %s\n", laddr, localChainID)
	fmt.Printf("genesis replay: %d genesis txs = %d mainnet genesis (%d failed) + %d history + %d state probes, in %s, gas mode %q, signatures skipped\n",
		idx, countKind(slots, "genesis"), genesisFailed, len(rows), idx-countKind(slots, "genesis")-len(rows), time.Since(t0).Round(time.Second), gasMode)

	if hk.report != nil {
		return hk.report(rows, outs)
	}

	// Per-tx lines for the slice, then the summary.
	found, replayed, matching, cross := 0, 0, 0, 0
	allOK, allMatch := 0, 0
	firstMismatch, histMismatch := "none", "none"
	lastAfter := ""
	for i, r := range rows {
		o := outs[i]
		mainRes := "success"
		if !r.Result.OK {
			mainRes = "failed(" + r.Result.Error + ")"
		}
		localRes := "success"
		if !o.ok {
			localRes = "failed(" + firstLine(o.err) + ")"
		}
		match := o.done && o.ok == r.Result.OK && (o.ok || o.err == r.Result.Error)
		if o.done {
			allOK++
			if match {
				allMatch++
			} else if histMismatch == "none" {
				_, what, _ := entry(r.Tx.Tx)
				histMismatch = fmt.Sprintf("%d %s local=%s mainnet=%s", r.Result.Height, what, localRes, mainRes)
			}
		}
		h := r.Result.Height
		if h < from || h > to {
			continue
		}
		caller, fn, msgs := realmCall(r.Tx.Tx, realm)
		via := graph.chain(r.Tx.Tx, realm)
		if via == "" && o.movedBy > directTransfers(r.Tx.Tx, realm) {
			if _, what, ok := otherCall(r.Tx.Tx, realm); ok {
				via = what + " (moved " + realm + " tokens, per local events)"
			}
		}
		changed := o.before != "" && o.before != o.after
		if fn == "" && via == "" && !changed {
			continue
		}
		suffix := ""
		if via != "" || fn == "" {
			cross++
			suffix = " cross-realm via " + via
			if via == "" {
				suffix = " cross-realm (state changed, no static path)"
			}
		}
		if fn == "" {
			c, what, _ := entry(r.Tx.Tx)
			fmt.Printf("state before %d: %s\n", h, o.before)
			fmt.Printf("%d %s %s %s mainnet=%s%s\n", h, c, what, localRes, mainRes, suffix)
			fmt.Printf("state after %d: %s\n", h, o.after)
			lastAfter = o.after
			continue
		}
		found++
		if o.done {
			replayed++
		}
		if match {
			matching++
		} else if firstMismatch == "none" {
			firstMismatch = fmt.Sprintf("%d %s.%s local=%s mainnet=%s", h, realm, fn, localRes, mainRes)
		}
		m := "match"
		if !match {
			m = "MISMATCH"
		}
		fmt.Printf("state before %d: %s\n", h, o.before)
		fmt.Printf("%d %s %s.%s %s mainnet=%s %s realm-msgs=%d%s\n", h, caller, realm, fn, localRes, mainRes, m, msgs, suffix)
		fmt.Printf("state after %d: %s\n", h, o.after)
		lastAfter = o.after
	}

	// The last probe must agree with a real vm/qrender on the running node.
	c, err := client.NewHTTPClient(laddr)
	if err != nil {
		return err
	}
	q, err := c.ABCIQuery(context.Background(), "vm/qrender", []byte(realm+":"))
	if err != nil {
		return err
	}
	if q.Response.Error != nil {
		return fmt.Errorf("vm/qrender: %v", q.Response.Error)
	}
	h := sha256.Sum256(q.Response.Data)
	fmt.Printf("final vm/qrender %s: %d bytes sha256:%x; last probe: %s\n", realm, len(q.Response.Data), h[:6], lastAfter)
	fmt.Printf("all history: replayed %d of %d, matching %d; first mismatch: %s\n", allOK, len(rows), allMatch, histMismatch)
	fmt.Printf("txs found: %d\n", found)
	fmt.Printf("replayed: %d of %d, matching: %d\n", replayed, found, matching)
	fmt.Printf("cross-realm chains: %d\n", cross)
	fmt.Printf("first mismatch: %s\n", firstMismatch)
	switch {
	case found < 20:
		fmt.Printf("go/no-go: no-go only %d txs call %s in the slice\n", found, realm)
	case matching*10 < found*9:
		fmt.Printf("go/no-go: no-go %d of %d replayed txs disagree with mainnet\n", found-matching, found)
	case cross == 0:
		fmt.Printf("go/no-go: go %d of %d txs match mainnet; no cross-realm chain touches %s in this slice\n", matching, found, realm)
	default:
		fmt.Printf("go/no-go: go %d of %d txs match mainnet, %d cross-realm chains replayed (other realms calling into %s; no MsgCall into %s calls out)\n", matching, found, cross, realm, realm)
	}
	return nil
}

func countKind(s []slot, k string) int {
	n := 0
	for _, x := range s {
		if x.kind == k {
			n++
		}
	}
	return n
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

// tokenTransfers counts grc20 Transfer events of the realm's token between two
// accounts (not mint or burn) in a tx's events.
func tokenTransfers(evs []abci.Event, realm string) int {
	n := 0
	for _, e := range evs {
		ge, ok := e.(chain.Event)
		if !ok || ge.Type != "Transfer" {
			continue
		}
		var tok, from, to string
		for _, a := range ge.Attributes {
			switch a.Key {
			case "token":
				tok = a.Value
			case "from":
				from = a.Value
			case "to":
				to = a.Value
			}
		}
		if strings.HasPrefix(tok, realm+".") && from != "" && to != "" {
			n++
		}
	}
	return n
}

// directTransfers counts the tx's own Transfer/TransferFrom calls into realm:
// a token transfer beyond these was made by another realm.
func directTransfers(tx std.Tx, realm string) int {
	n := 0
	for _, m := range tx.Msgs {
		if c, ok := m.(vm.MsgCall); ok && c.PkgPath == realm && (c.Func == "Transfer" || c.Func == "TransferFrom") {
			n++
		}
	}
	return n
}

func otherCall(tx std.Tx, realm string) (string, string, bool) {
	for _, m := range tx.Msgs {
		if c, ok := m.(vm.MsgCall); ok && c.PkgPath != realm && c.Func != "Approve" {
			return c.Caller.String(), c.PkgPath + "." + c.Func, true
		}
	}
	return "", "", false
}
