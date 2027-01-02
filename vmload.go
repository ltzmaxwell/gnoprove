package main

import (
	"fmt"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	vmtest "github.com/gnolang/gno/gnovm/pkg/test"
	"github.com/gnolang/gno/tm2/pkg/std"
	"github.com/gnolang/gno/tm2/pkg/store"
)

// The limits of one transaction on the chain: the keeper's maxAllocTx, and the
// gas of a whole block.
const (
	loadAlloc = 500_000_000
	loadGas   = 3_000_000_000
)

// loadCaller is the account that puts the package on the chain.
const loadCaller = "g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5"

// isPackage reports whether the folder c is read from is a package for the VM:
// a module file says so. Without one it is a folder of loose programs.
func (c *packageCheck) isPackage() bool {
	if abs, _ := filepath.Abs(c.dir); realmFileSet[abs] || isFileTest(c.given[0].Name) {
		return false
	}
	return c.moduleFile() != nil
}

func (c *packageCheck) moduleFile() *std.MemFile {
	for _, name := range []string{"gnomod.toml", "gno.mod"} {
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(c.dir), name)); err == nil {
			return &std.MemFile{Name: name, Body: string(b)}
		}
	}
	return nil
}

// refusedByVM is why the VM does not take c, "" when it does: the chain's type
// check, its loader and the package's start, under the limits of a transaction.
// When it takes c, typed is what otherType finds.
func (c *packageCheck) refusedByVM() (why, typed string) {
	home := c.home
	if home == "" {
		home = "gno.land/r/gnoprove/" + c.pkg.Name()
	}
	mod := &std.MemFile{Name: "gnomod.toml", Body: gnolang.GenGnoModLatest(home)}
	if c.isPackage() {
		mod = c.moduleFile()
	}
	mpkg := &std.MemPackage{Name: c.pkg.Name(), Path: home, Type: gnolang.MPUserProd, Files: []*std.MemFile{mod}}
	for _, f := range c.files {
		if f.Name != ".gnobuiltins.gno" {
			name := f.Name
			if isFileTest(name) { // it is loaded as a program of its own
				name = "main.gno"
			}
			mpkg.Files = append(mpkg.Files, &std.MemFile{Name: name, Body: f.Body})
		}
	}
	mpkg.Sort()

	_, gs := vmtest.ProdStore(gnoRoot(c.dir), io.Discard, nil)
	gas := store.NewGasMeter(loadGas)
	m := gnolang.NewMachineWithOptions(gnolang.MachineOptions{
		Output: io.Discard, Store: gs, Context: vmtest.Context(loadCaller, home, nil),
		MaxAllocBytes: loadAlloc, GasMeter: gas, ReviveEnabled: true,
	})
	defer m.Release()
	defer func() {
		if r := recover(); r != nil {
			why = noteLine(fmt.Sprint(r))
			if tv, ok := r.(*gnolang.TypedValue); ok {
				why = noteLine(tv.Sprint(m))
			}
		}
	}()
	if err := vmtest.LoadImports(gs, mpkg, true); err != nil {
		return noteLine(err.Error()), ""
	}
	opts := gnolang.TypeCheckOptions{Getter: gs, TestGetter: gs, Mode: gnolang.TCGenesisStrict, ProdOnly: true, Fset: token.NewFileSet()}
	if _, err := gnolang.TypeCheckMemPackage(mpkg, opts); err != nil {
		return noteLine(err.Error()), ""
	}
	m.RunMemPackage(mpkg, true)
	return "", c.otherType(gs, home)
}

// noteLine is the first line of a message, cut to what fits in a note.
func noteLine(msg string) string {
	msg, _, _ = strings.Cut(strings.TrimSpace(msg), "\n")
	if len(msg) > 200 {
		msg = msg[:200] + "..."
	}
	if msg == "" {
		return "no reason given"
	}
	return msg
}
