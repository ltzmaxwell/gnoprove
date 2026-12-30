package main

import (
	"go/types"
	"strings"
	"testing"
)

// TestAttack16Refusals: a range whose subject gets a new value in its body.
func TestAttack16Refusals(t *testing.T) {
	for name, want := range map[string]string{
		"range_map_variable_reassigned":       "m gets a new value inside the loop that ranges over it",
		"range_map_subject_reassigned":        "p.M gets a new value inside the loop that ranges over it",
		"range_subject_set_by_an_inner_range": "ranging over slice s whose elements are read",
	} {
		if _, errs := attack10(t, name); !strings.Contains(errs, want) {
			t.Errorf("%s: no refusal with %q, got %q", name, want, errs)
		}
	}
}

// TestLeadsTo: a callback that returns an error gives a library nothing it writes.
func TestLeadsTo(t *testing.T) {
	const lib = `package p

type Box struct{ N int }
type once struct{ err error }

func (o *once) do(f func() error) error { o.err = f(); return o.err }

func Run(o *once, f func() error) error { return o.do(f) }
func Put(f func() *Box)                 { f().N = 1 }
`
	ti := checkTypes("p.gno", []byte(lib))
	tr := &translator{ti: ti}
	for _, c := range []struct {
		fn    string
		param int
		want  bool
	}{{"Run", 1, false}, {"Put", 0, true}} {
		fn := funcNamed(ti, c.fn)
		k := tr.writeKindsVia(fn, c.param, false, returned)
		if got := codeReturns(fn.Signature().Params().At(c.param).Type(), k, nilSeen()); got != c.want {
			t.Errorf("%s: %v, want %v", c.fn, got, c.want)
		}
	}
}

func funcNamed(ti *typeIndex, name string) *types.Func {
	return ti.pkg.Scope().Lookup(name).(*types.Func)
}

func nilSeen() map[types.Type]bool { return map[types.Type]bool{} }

// TestResultsOfOneCallShare: one result of a library call may hold another, so
// what leaves the realm by the first takes the second with it.
func TestResultsOfOneCallShare(t *testing.T) {
	_, tr := runTempRealms(t, map[string]string{
		"p/gno.land/p/demo/num/gnomod.toml": "module = \"gno.land/p/demo/num\"\ngno = \"0.9\"\n",
		"p/gno.land/p/demo/num/num.gno":     "package num\n\ntype Box struct{ N int }\n\ntype T struct{ in *Box }\n\nfunc New() (*T, *Box) {\n\tb := &Box{}\n\treturn &T{b}, b\n}\n\nfunc (t *T) Inc() { t.in.N++ }\n",
		"w.gno":                             "// PKGPATH: gno.land/r/demo/share\npackage share\n\nimport \"gno.land/p/demo/num\"\n\n// @ invariant priv != nil ==> owns(priv.N) && priv.N == 0\n\nvar (\n\tTok  *num.T\n\tpriv *num.Box\n)\n\nfunc init() { Tok, priv = num.New() }\n",
	}, "w.gno")
	if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "names priv, which left the realm by an exported package variable (as Tok)") {
		t.Errorf("Tok holds priv: %q", got)
	}
}
