package main

import (
	"go/types"
	"strings"
	"testing"
)

// TestAttack13Emits: what round 13 proved wrongly and now has its true meaning,
// or is refused.
func TestAttack13Emits(t *testing.T) {
	for name, want := range map[string]string{
		"nil_pointer_from_a_map":        "e := ((ok ? m.map_Int_Ref[1] : null) == null ? nilBox",
		"nil_pointer_from_an_assertion": " : null) == null ? nilBox",
		"nil_pointer_from_a_range":      "e := (pg1 == null ? nilBox",
	} {
		vpr, errs := attack10(t, name)
		if errs != "" || !strings.Contains(vpr, want) {
			t.Errorf("%s: no %q in the translation, refusals %q", name, want, errs)
		}
	}
	for name, want := range map[string]string{
		"variable_named_old":           "old is a variable of this package",
		"variable_named_like_a_helper": "strLt is a variable of this package",
		"variable_named_like_a_ghost":  "limit is a variable of this package",
		"type_named_old":               "old is a type of this package",
		"type_named_like_a_ghost":      "lim is a type of this package",
		"ite_of_two_types":             "the two results of ite are a bool and a ",
	} {
		if _, errs := attack10(t, name); !strings.Contains(errs, want) {
			t.Errorf("%s: want %q, got %q", name, want, errs)
		}
	}
	for name, want := range map[string]string{
		"imports_that_share_a_name":          "ensures res0 == box_gno__X2Eland__p__demo__two__foo_T(",
		"library_object_given_an_address":    "exhale acc(globals().glob_X, ",
		"library_closure_given_an_address":   "exhale acc(globals().glob_X, ",
		"library_object_given_an_element":    "exhale acc(globals().glob_O, ",
		"variable_read_before_a_call":        "pg1 := globals().glob_X\n",
		"embedded_field_set_by_an_interface": "may break what the predicate says, so it is not given back",
		"function_type_that_writes":          "assert rlm(globals().glob_X) == (tmp0 != null ? rlm(tmp0) : 1)",
	} {
		if vpr, _ := realmRun(t, "../../fp/"+name+"/realms", "witness.gno"); !strings.Contains(vpr, want) {
			t.Errorf("%s: no %q in\n%s", name, want, vpr)
		}
	}
	for name, what := range map[string]string{"library_runs_a_foreign_method": "oth.S", "receiver_holds_a_foreign_object": "receiver"} {
		_, tr := realmRun(t, "../../fp/"+name+"/realms", "witness.gno")
		if got, want := strings.Join(tr.errs, "\n"), "in a method it calls on "+what+", which may be another realm's object"; !strings.Contains(got, want) {
			t.Errorf("%s: want %q, got %q", name, want, got)
		}
	}
}

// TestSetOutside: outside code may write every exported variable of a realm,
// and none of a library; a file with no known path is read as one.
func TestSetOutside(t *testing.T) {
	for _, c := range []struct {
		path, v string
		want    bool
	}{
		{"gno.land/r/demo/p", "X", true},
		{"gno.land/r/demo/p", "x", false},
		{"gno.land/p/demo/p", "X", false},
		{"", "X", false},
	} {
		ti := &typeIndex{realm: c.path, pkg: types.NewPackage("gno.land/p/translated/p", "p"), takes: []types.Type{types.Typ[types.Int]}, pointed: map[string]bool{}}
		if got := ti.setOutside(types.NewVar(0, ti.pkg, c.v, types.Typ[types.Int]), "p"); got != c.want {
			t.Errorf("%s.%s set from outside: %v, want %v", c.path, c.v, got, c.want)
		}
	}
}

// TestSetThroughEmbedded: an embedded field shows what it holds, even where
// its type has a hidden name.
func TestSetThroughEmbedded(t *testing.T) {
	for _, in := range []string{"In", "in"} {
		vpr, _ := translateOneBlind(t, strings.ReplaceAll(`package p

var X int

type IN struct{ P *int }

type Arg struct{ IN }

func Set(a Arg) { *a.P = 1 }

// @ ensures result == 0
func Get() int { return X }
`, "IN", in))
		if !strings.Contains(vpr, "res0 := globals().glob_X") {
			t.Errorf("embedding %s: X is read as a fixed value in\n%s", in, vpr)
		}
	}
}
