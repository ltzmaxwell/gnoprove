package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/gnolang/gno/gno.land/pkg/gnoland"
	"github.com/gnolang/gno/tm2/pkg/amino"
	"github.com/gnolang/gno/tm2/pkg/bft/rpc/client"
	ctypes "github.com/gnolang/gno/tm2/pkg/bft/rpc/core/types"
	"github.com/gnolang/gno/tm2/pkg/std"
)

// Result is mainnet's recorded DeliverTx outcome for one archived tx.
type Result struct {
	Height int64  `json:"height"`
	Index  int    `json:"index"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Log    string `json:"log,omitempty"`
	Gas    int64  `json:"gas_used"`
}

func sendBatch(b *client.RPCBatch) ([]any, error) {
	var err error
	for try := 0; try < 5; try++ {
		var res []any
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		res, err = b.Send(ctx)
		cancel()
		if err == nil {
			return res, nil
		}
		time.Sleep(time.Duration(try+1) * 2 * time.Second)
	}
	return nil, err
}

// annotate gives each tx of a tx-archive backup its height and mainnet result:
// block metas find the blocks with txs, block bodies pin each archived tx by
// the hash of its JSON, block_results give the DeliverTx outcome.
func annotate(remote, archive, out string, from, to int64) error {
	c, err := client.NewHTTPClient(remote)
	if err != nil {
		return err
	}
	heights, err := txHeights(c, from, to)
	if err != nil {
		return err
	}
	return annotateHeights(c, heights, archive, out)
}

// txHeights lists the blocks in [from, to] that hold txs, from block metas.
func txHeights(c *client.RPCClient, from, to int64) ([]int64, error) {
	var heights []int64
	for lo := from; lo <= to; lo += 1000 {
		b := c.NewBatch()
		for h := lo; h <= to && h < lo+1000; h += 20 {
			b.BlockchainInfo(h, min(h+19, to, lo+999))
		}
		res, err := sendBatch(b)
		if err != nil {
			return nil, fmt.Errorf("blockchain %d: %w", lo, err)
		}
		var hs []int64
		for _, r := range res {
			for _, m := range r.(*ctypes.ResultBlockchainInfo).BlockMetas {
				if m.Header.NumTxs > 0 {
					hs = append(hs, m.Header.Height)
				}
			}
		}
		for i := len(hs) - 1; i >= 0; i-- { // metas come newest first
			heights = append(heights, hs[i])
		}
		sortInts(heights)
	}
	return heights, nil
}

func annotateHeights(c *client.RPCClient, heights []int64, archive, out string) error {
	type btx struct {
		hash [32]byte
		res  Result
	}
	var chain []btx
	for i := 0; i < len(heights); i += 50 {
		bb, br := c.NewBatch(), c.NewBatch()
		for _, h := range heights[i:min(i+50, len(heights))] {
			bb.Block(&h)
			br.BlockResults(&h)
		}
		blocks, err := sendBatch(bb)
		if err != nil {
			return err
		}
		results, err := sendBatch(br)
		if err != nil {
			return err
		}
		for k := range blocks {
			blk := blocks[k].(*ctypes.ResultBlock).Block
			dts := results[k].(*ctypes.ResultBlockResults).Results.DeliverTxs
			if len(dts) != len(blk.Txs) {
				return fmt.Errorf("height %d: %d txs, %d results", blk.Height, len(blk.Txs), len(dts))
			}
			for j, tx := range blk.Txs {
				r := Result{Height: blk.Height, Index: j, OK: dts[j].IsOK(), Log: dts[j].Log, Gas: dts[j].GasUsed}
				if dts[j].Error != nil {
					r.Error = dts[j].Error.Error()
				}
				var stx std.Tx
				if err := amino.Unmarshal(tx, &stx); err != nil {
					return fmt.Errorf("height %d tx %d: %w", blk.Height, j, err)
				}
				chain = append(chain, btx{sha256.Sum256(amino.MustMarshalJSON(stx)), r})
			}
		}
	}
	in, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer in.Close()
	o, err := os.Create(out)
	if err != nil {
		return err
	}
	defer o.Close()
	w := bufio.NewWriter(o)
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<20), 64<<20)
	n := 0
	for sc.Scan() {
		var tx gnoland.TxWithMetadata
		if err := amino.UnmarshalJSON(sc.Bytes(), &tx); err != nil {
			return fmt.Errorf("archive line %d: %w", n+1, err)
		}
		if n >= len(chain) {
			return fmt.Errorf("archive has more txs than the chain (%d)", len(chain))
		}
		if sha256.Sum256(amino.MustMarshalJSON(tx.Tx)) != chain[n].hash {
			return fmt.Errorf("archive tx %d does not match height %d index %d", n, chain[n].res.Height, chain[n].res.Index)
		}
		tx.Metadata.BlockHeight = chain[n].res.Height
		tx.Metadata.ChainID = "gnoland-1"
		tx.Metadata.GasUsed = chain[n].res.Gas
		line, _ := json.Marshal(struct {
			Tx     json.RawMessage `json:"tx"`
			Result Result          `json:"result"`
		}{amino.MustMarshalJSON(tx), chain[n].res})
		w.Write(line)
		w.WriteByte('\n')
		n++
	}
	if n != len(chain) {
		return fmt.Errorf("archive has %d txs, chain %d", n, len(chain))
	}
	fmt.Fprintf(os.Stderr, "annotated %d txs in %d blocks\n", n, len(heights))
	return w.Flush()
}

func sortInts(a []int64) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}
