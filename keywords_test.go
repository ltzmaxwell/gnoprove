package main

import (
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestSelfCheckKeywordName translates, through the real emitter, a package
// that uses each Viper keyword as a function, parameter, local, field and
// type name: the output is clean, and reverting ident's mangling is flagged.
func TestSelfCheckKeywordName(t *testing.T) {
	var kws []string
	for k := range viperKeywords {
		// A Go keyword cannot name anything in Gno; true, false and copy are
		// predeclared, which the type checker lets a package shadow only oddly.
		if !token.IsKeyword(k) && k != "true" && k != "false" && k != "copy" {
			kws = append(kws, k)
		}
	}
	sort.Strings(kws)
	dir := t.TempDir()
	// A type and its field; a function and its parameter; a local. Go lets
	// no two package-level names agree, so each shape is its own package.
	shapes := []string{`package demo

type %[1]s struct {
	%[1]s int
}

// @ requires acc(p.%[1]s)
// @ ensures  acc(p.%[1]s) && res == p.%[1]s
func get(p *%[1]s) (res int) { return p.%[1]s }
`, `package demo

// @ requires 0 <= %[1]s && %[1]s < 100
// @ ensures  res == %[1]s
func %[1]s(%[1]s int) (res int) { return %[1]s }
`, `package demo

// @ requires 0 <= a && a < 100
// @ ensures  res == a
func f(a int) (res int) {
	%[1]s := a
	return %[1]s
}
`}
	for _, k := range kws {
		for i, shape := range shapes {
			path := filepath.Join(dir, fmt.Sprintf("%s%d.gno", k, i))
			if err := os.WriteFile(path, []byte(fmt.Sprintf(shape, k)), 0o644); err != nil {
				t.Fatal(err)
			}
			vpr, tr, err := translatePackage([]string{path}, false)
			if err == nil && len(tr.errs) > 0 {
				err = fmt.Errorf("%s", strings.Join(tr.errs, "; "))
			}
			if err != nil {
				t.Errorf("%s/%d: translate: %v", k, i, err)
				continue
			}
			for _, f := range selfCheck(vpr) {
				t.Errorf("%s/%d: %s", k, i, f)
			}
			// Undo the emitter's mangling: the check must now see the keyword.
			raw := regexp.MustCompile(`\b`+k+`_g\b`).ReplaceAllString(vpr, k)
			if raw == vpr {
				if i > 0 {
					t.Errorf("%s/%d: the emitter did not mangle it", k, i)
				}
				continue // a type and its field are emitted prefixed
			}
			flagged := false
			for _, f := range selfCheck(raw) {
				flagged = flagged || strings.Contains(f, "Viper keyword")
			}
			if !flagged {
				t.Errorf("%s/%d: selfCheck does not flag a declaration named %s", k, i, k)
			}
		}
	}
}

// TestEnvParamIsMangled: the function value's generated parameter is never
// a Gno name, so a package function named f or fval cannot collide with it.
func TestEnvParamIsMangled(t *testing.T) {
	if got := ident(envParam); got == envParam {
		t.Errorf("a Gno name %q is not mangled: it would collide with the generated parameter", envParam)
	}
	if got := ident("f"); got != "f" {
		t.Errorf("f is mangled to %q; only the generated parameter was renamed", got)
	}
}
