package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	gno "github.com/gnolang/gno/gnovm/pkg/gnolang"
	"github.com/gnolang/gno/gnovm/pkg/packages"
	"github.com/gnolang/gno/gnovm/pkg/test"
)

type root struct {
	realm string
	name  string
	tv    gno.TypedValue
}

// vmState is what one filetest transaction left behind: the store and the
// package variables, which are the roots of the object graph walk.
type vmState struct {
	st    gno.TransactionStore
	w     *walkGraph
	roots []root
	names map[string]map[string]gno.TypedValue
	mods  []string
}

func runScenario(sc scenario, mods map[string]string, gnoRoot string) (*vmState, error) {
	pkgs := make(packages.PkgList, 0, len(mods))
	var paths []string
	for mod, dir := range mods {
		pkgs = append(pkgs, &packages.Package{ImportPath: mod, Dir: dir})
		paths = append(paths, mod)
	}
	sort.Strings(paths)
	if sc.run != "" {
		paths = append(paths, sc.run)
	}
	base, ts := test.StoreWithOptions(gnoRoot, io.Discard, test.StoreOptions{
		WithExamples: true,
		Testing:      true,
		Packages:     pkgs,
	})
	rec := &recStore{Store: ts, paths: map[string]bool{}}
	opts := &test.TestOptions{BaseStore: base, TestStore: rec, RootDir: gnoRoot, Output: io.Discard, Error: io.Discard}
	src, err := os.ReadFile(sc.file)
	if err != nil {
		return nil, err
	}
	if _, _, _, err := opts.RunFiletest(filepath.Base(sc.file), src, rec); err != nil {
		return nil, err
	}
	st := rec.last
	if st == nil {
		return nil, fmt.Errorf("filetest left no transaction store")
	}
	vm := &vmState{st: st, w: newWalkGraph(st, paths), names: map[string]map[string]gno.TypedValue{}}
	vm.mods = paths
	for _, mod := range paths {
		pv := safePackage(st, mod)
		if pv == nil {
			continue
		}
		var fb []gno.Name
		if mod == sc.run {
			fb = declNames(src)
		} else if dir, ok := mods[mod]; ok {
			fb = declNamesDir(dir)
		}
		vm.addPackage(pv, fb)
	}
	if len(vm.names) == 0 {
		return nil, fmt.Errorf("no package loaded")
	}
	return vm, nil
}

func safePackage(st gno.TransactionStore, path string) (pv *gno.PackageValue) {
	defer func() {
		if recover() != nil {
			pv = nil
		}
	}()
	return st.GetPackage(path, true)
}

func (vm *vmState) addPackage(pv *gno.PackageValue, fallback []gno.Name) {
	blk := blockOf(pv.Block)
	if blk == nil {
		return
	}
	names := blockNames(blk)
	if len(names) == 0 {
		names = fallback
	}
	byName := map[string]gno.TypedValue{}
	for i, tv := range blk.Values {
		name := fmt.Sprintf("#%d", i)
		if i < len(names) && names[i] != "" {
			name = string(names[i])
		}
		byName[name] = tv
		vm.roots = append(vm.roots, root{realm: pv.PkgPath, name: name, tv: tv})
	}
	vm.names[pv.PkgPath] = byName
}

func blockOf(v gno.Value) *gno.Block {
	switch b := v.(type) {
	case *gno.Block:
		return b
	}
	return nil
}

func blockNames(b *gno.Block) (names []gno.Name) {
	defer func() {
		if recover() != nil {
			names = nil
		}
	}()
	if b.Source == nil {
		return nil
	}
	return b.Source.GetBlockNames()
}

// exposedUnit is one dynamic exposure: the realm of the unit and the first
// holder path that reached it.
type exposedUnit struct {
	uid      gno.ObjectID
	realm    string
	holder   string
	holderRe string
}

// exposed walks every package root and records units from other realms.
func (vm *vmState) exposed() map[gno.ObjectID]exposedUnit {
	out := map[gno.ObjectID]exposedUnit{}
	for _, rt := range vm.roots {
		vm.w.walk(rt.tv, rt.name, func(o gno.Object, oid gno.ObjectID, path string) {
			u := vm.w.unitOf(o)
			r := vm.w.unitRealm(u)
			if r == "" || r == rt.realm {
				return
			}
			if _, ok := out[u]; ok {
				return
			}
			var eu exposedUnit
			eu.uid = u
			eu.realm = r
			eu.holder = rt.realm + ":" + path
			eu.holderRe = rt.realm
			out[u] = eu
		})
	}
	return out
}
