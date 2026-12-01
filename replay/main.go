// Command replay backs the T55 spike: annotate a tx-archive backup with
// mainnet heights and results, then replay it into a local in-process node.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: replay annotate|scan|code|run|check|frames [flags]")
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	remote := fs.String("remote", "https://rpc.gno.land", "mainnet RPC")
	archive := fs.String("archive", "", "tx-archive backup (annotate) or annotated file (run)")
	out := fs.String("out", "", "output file")
	from := fs.Int64("from", 1, "first block")
	to := fs.Int64("to", 0, "last block")
	gnoroot := fs.String("gnoroot", "", "gno checkout")
	genesis := fs.String("genesis", "", "mainnet /genesis response")
	realm := fs.String("realm", "", "realm path")
	probe := fs.String("probe", "", "extra Gno exprs the state probe prints, ';'-separated ($CALLER, $ARG)")
	nodeDir := fs.String("node-dir", "", "local node root")
	gasMode := fs.String("gas-mode", "", `genesis gas_replay_mode: "" (strict) or "source"`)
	allBal := fs.Bool("all-balances", false, "keep every mainnet genesis balance")
	planPath := fs.String("plan", "", "check: a gnoprove -replay plan")
	mutate := fs.Bool("mutate", false, "check: flip one comparison in one evaluated clause; frames: claim the signer is Previous below the root")
	fs.Parse(os.Args[2:])
	var err error
	switch os.Args[1] {
	case "annotate":
		err = annotate(*remote, *archive, *out, *from, *to)
	case "scan":
		err = scan(*remote, *realm, *from, *to)
	case "code":
		err = onchainCode(*remote, *gnoroot, *realm, *out)
	case "check":
		err = check(*planPath, *gnoroot, *genesis, *archive, *realm, *probe, *nodeDir, *gasMode, *from, *to, *allBal, *mutate)
	case "frames":
		err = frames(*gnoroot, *genesis, *archive, *realm, *probe, *nodeDir, *gasMode, *from, *to, *allBal, *mutate)
	case "run":
		err = run(*gnoroot, *genesis, *archive, *realm, *probe, *nodeDir, *gasMode, *from, *to, *allBal)
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "replay:", err)
		os.Exit(1)
	}
}
