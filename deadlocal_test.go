package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A block's own variable means nothing after the block. Every package name a
// function uses gets such a dead variable of the same name at the function's
// top: what is emitted must stay as with a fresh name, or the tool must refuse.
func TestDeadLocalChangesNothing(t *testing.T) {
	files, err := filepath.Glob("testdata/*.gno")
	if err != nil {
		t.Fatal(err)
	}
	if testing.Short() {
		files = files[:len(files)/10]
	}
	tried := 0
	for _, f := range files {
		src := string(readFile(t, f))
		if strings.HasPrefix(src, "// PKGPATH:") {
			continue
		}
		path := filepath.Join(t.TempDir(), filepath.Base(f))
		_, ti, _ := translateAs(t, path, src)
		if ti == nil || !ti.ok || ti.pkg == nil {
			continue
		}
		ti = checkTypes(path, []byte(src)) // of the text as written, not as plain.go left it
		for _, name := range usedPkgNames(ti) {
			want, _, wantErrs := translateAs(t, path, withDeadLocal(ti, src, name, name+"zq"))
			got, _, gotErrs := translateAs(t, path, withDeadLocal(ti, src, name, name))
			tried++
			if len(gotErrs) > len(wantErrs) {
				continue
			}
			ending := regexp.MustCompile(`\b` + name + `(zq|_[gls]\d*)\b`)
			got, want = ending.ReplaceAllString(got, name), ending.ReplaceAllString(want, name)
			if got != want && !forgetsMore[filepath.Base(f)] {
				t.Errorf("%s, dead %s:\n%s", f, name, firstLineDiff(got, want))
			}
		}
	}
	if tried < len(files)/4 {
		t.Errorf("only %d programs tried on %d files", tried, len(files))
	}
}

// forgetsMore: the dead variable costs these a private local's facts at a call
// that may come back in. That is stricter, so it is no wrong proof.
var forgetsMore = map[string]bool{"outside_call.gno": true}

func translateAs(t *testing.T, path, src string) (string, *typeIndex, []string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		return "", nil, []string{err.Error()}
	}
	return vpr, tr.ti, tr.refusals()
}

// usedPkgNames: the package's constants, variables and functions, and the
// imports, that some function body names.
func usedPkgNames(ti *typeIndex) (out []string) {
	for _, file := range ti.goFiles {
		for _, d := range file.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				ast.Inspect(fd.Body, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok && namesPackageThing(ti, id) && !slices.Contains(out, id.Name) {
						out = append(out, id.Name)
					}
					return true
				})
			}
		}
	}
	return out
}

func namesPackageThing(ti *typeIndex, id *ast.Ident) bool {
	switch o := ti.goInfo.Uses[id].(type) {
	case *types.PkgName:
		return true
	case *types.Const, *types.Var, *types.Func:
		return o.Pkg() == ti.pkg && o.Parent() == ti.pkg.Scope()
	}
	return false
}

// withDeadLocal puts the block in each function that uses name, on the line of
// its opening brace so that no line moves.
func withDeadLocal(ti *typeIndex, src, name, local string) string {
	var at []int
	for _, file := range ti.goFiles {
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			uses := false
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				uses = uses || ok && id.Name == name && namesPackageThing(ti, id)
				return true
			})
			if uses {
				at = append(at, ti.goFset.Position(fd.Body.Lbrace).Offset+1)
			}
		}
	}
	slices.Sort(at)
	for _, i := range slices.Backward(at) {
		src = src[:i] + fmt.Sprintf(" if 1 > 2 { %s := 0; _ = %s }; ", local, local) + src[i:]
	}
	return src
}
