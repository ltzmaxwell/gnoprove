package main

import (
	"fmt"
	"regexp"
	"sort"

	"github.com/gnolang/gno/gno.land/pkg/sdk/vm"
	"github.com/gnolang/gno/tm2/pkg/amino"
	"github.com/gnolang/gno/tm2/pkg/bft/rpc/client"
	ctypes "github.com/gnolang/gno/tm2/pkg/bft/rpc/core/types"
	"github.com/gnolang/gno/tm2/pkg/std"
)

var importRe = regexp.MustCompile(`"(gno\.land/r/[^"]+)"`)

// scan counts, per realm, the txs that call it (MsgCall, or MsgRun importing
// it), to choose the realm and slice before the tx-archive backup.
func scan(remote, realm string, from, to int64) error {
	c, err := client.NewHTTPClient(remote)
	if err != nil {
		return err
	}
	heights, err := txHeights(c, from, to)
	if err != nil {
		return err
	}
	count := map[string]int{}
	first, last := map[string]int64{}, map[string]int64{}
	for i := 0; i < len(heights); i += 50 {
		b := c.NewBatch()
		for _, h := range heights[i:min(i+50, len(heights))] {
			b.Block(&h)
		}
		res, err := sendBatch(b)
		if err != nil {
			return err
		}
		for _, r := range res {
			blk := r.(*ctypes.ResultBlock).Block
			for _, raw := range blk.Txs {
				var tx std.Tx
				if amino.Unmarshal(raw, &tx) != nil {
					continue
				}
				seen := map[string]bool{}
				for _, m := range tx.Msgs {
					switch m := m.(type) {
					case vm.MsgCall:
						seen[m.PkgPath] = true
					case vm.MsgRun:
						for _, f := range m.Package.Files {
							for _, s := range importRe.FindAllStringSubmatch(f.Body, -1) {
								seen[s[1]] = true
							}
						}
					}
				}
				if seen[realm] {
					fmt.Printf("%d %s\n", blk.Height, describe(tx))
				}
				for p := range seen {
					count[p]++
					if first[p] == 0 {
						first[p] = blk.Height
					}
					last[p] = blk.Height
				}
			}
		}
	}
	var ps []string
	for p := range count {
		ps = append(ps, p)
	}
	sort.Slice(ps, func(i, j int) bool { return count[ps[i]] > count[ps[j]] })
	fmt.Printf("blocks with txs in %d..%d: %d\n", from, to, len(heights))
	for _, p := range ps[:min(40, len(ps))] {
		fmt.Printf("%6d %s (heights %d..%d)\n", count[p], p, first[p], last[p])
	}
	return nil
}

func describe(tx std.Tx) string {
	s := ""
	for _, m := range tx.Msgs {
		switch m := m.(type) {
		case vm.MsgCall:
			s += " call:" + m.PkgPath + "." + m.Func
		case vm.MsgRun:
			s += " run"
			for _, f := range m.Package.Files {
				for _, i := range importRe.FindAllStringSubmatch(f.Body, -1) {
					s += ":" + i[1]
				}
			}
		default:
			s += " " + m.Type()
		}
	}
	return s
}
