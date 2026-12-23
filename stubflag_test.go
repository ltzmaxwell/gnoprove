package main

import (
	"strings"
	"testing"
)

// TestNopanicStubFlags runs the T307b fixtures: flagged speclib stubs, the
// nil shape and the ghost rule, each through the backend.
func TestNopanicStubFlags(t *testing.T) {
	const dir = "testdata/nopanic/stub"
	refused := func(file, want string) func(t *testing.T) {
		return func(t *testing.T) {
			r := npifProveIn(t, dir, file)
			for _, e := range r.refusals {
				if strings.Contains(e, want) {
					return
				}
			}
			t.Fatalf("no refusal %q, got %v", want, r.refusals)
		}
	}
	listed := func(file string, want ...string) func(t *testing.T) {
		return func(t *testing.T) {
			r := npifProveIn(t, dir, file)
			if len(r.refusals) > 0 {
				t.Fatalf("refused: %v", r.refusals)
			}
			if strings.Join(r.listed, "|") != strings.Join(want, "|") {
				t.Fatalf("nopanic list = %q, want %q\n%s", r.listed, want, r.text)
			}
		}
	}
	fails := func(file, check string) func(t *testing.T) {
		return func(t *testing.T) {
			r := npifProveIn(t, dir, file)
			if len(r.refusals) > 0 {
				t.Fatalf("refused: %v", r.refusals)
			}
			if len(r.listed) != 0 {
				t.Fatalf("listed %q although a check fails", r.listed)
			}
			for _, l := range r.failing {
				if strings.Contains(l, check) {
					return
				}
			}
			t.Fatalf("no failing check %q; failing lines %q\n%s", check, r.failing, r.text)
		}
	}
	// 1-4: a flagged stub is a proved callee, an unflagged one is not.
	t.Run("ok", listed("npstub_ok.gno", "Release"))
	t.Run("unflagged", refused("npstub_unflagged.gno", "calls avl_Tree_GetByIndex, which is not nopanic"))
	t.Run("cond_ok", listed("npstub_cond_ok.gno", "F", "G"))
	t.Run("cond_unbounded", fails("npstub_cond.gno", "// nopanic: callee condition"))
	t.Run("add_max", fails("npstub_addmax.gno", "// nopanic: callee condition"))
	t.Run("sub_min", fails("npstub_submin.gno", "// nopanic: callee condition"))
	t.Run("nil_receiver", fails("npstub_nilrecv.gno", "// nopanic: callee condition"))
	t.Run("realm_write", fails("npstub_realmwrite.gno", "// nopanic: library write"))
	t.Run("realm_write_embedded", fails("npstub_realmwrite_emb.gno", "// nopanic: library write"))
	// T308: a value tree field or global is never nil; a pointer or embedded one may be.
	t.Run("value_field", listed("npvalue_field.gno", "Owner", "G"))
	t.Run("value_ptrfield", fails("npvalue_ptrfield.gno", "// nopanic: callee condition"))
	t.Run("value_ledgerptr", fails("npvalue_ledgerptr.gno", "// nopanic: callee condition"))
	t.Run("value_embedded", fails("npvalue_embedded.gno", "// nopanic: callee condition"))
	// T308: a basic-kind value receiver (address.String) is not a library write.
	t.Run("addr_string", listed("npaddr_string.gno", "Key"))
	// T308 goal 3: a nopanic *T method under a type invariant translates; the
	// guarded grant covers c.n once c != nil, and only a nil receiver fails.
	t.Run("inv_recv_ok", listed("npinv_recv_ok.gno", "(*C).Get"))
	t.Run("inv_recv_plain", fails("npinv_recv_plain.gno", "// nopanic: nil"))
	t.Run("inv_recv_guard", listed("npinv_recv_guard.gno", "(*C).Get"))
	t.Run("inv_recv_nil", func(t *testing.T) {
		r := npifProveIn(t, dir, "npinv_recv_nil.gno")
		if len(r.refusals) > 0 || strings.Join(r.listed, "|") != "(*C).Get|G" {
			t.Fatalf("refused %v, listed %q; want Get and G listed, F not\n%s", r.refusals, r.listed, r.text)
		}
		// G's non-nil call passes, so F fails on the nil receiver alone.
		if !strings.Contains(r.text, "precondition of method C_Get might not hold. Assertion c != null might not hold") {
			t.Fatalf("F's call to Get did not fail on c != nil; failing lines %q\n%s", r.failing, r.text)
		}
	})
	t.Run("user_flag", refused("npstub_userflag.gno", "nopanic on an assume func in a user file is unsupported"))
	// The nil shape: only the universe nil against an interface.
	t.Run("nil_ok", listed("npnil_ok.gno", "F", "G", "H"))
	t.Run("nil_typed", listed("npnil_typed.gno", "Ptr", "Slice", "Map"))
	t.Run("nil_func", refused("npnil_func.gno", "converting a function value to an interface"))
	t.Run("nil_shadow", refused("npnil_shadow.gno", "gives nil a meaning of its own"))
	t.Run("nil_two", refused("npnil_two.gno", "interface comparison"))
	t.Run("nil_concrete", refused("npnil_concrete.gno", "interface comparison"))
	// Ghost rule: avl/ledger's functions, never a user's bodiless one.
	t.Run("ghost_lib", listed("npghost_lib.gno", "F"))
	t.Run("ghost_user", refused("npghost_user.gno", "nopanic: call to f in F is unsupported"))
	// Generated encodings (A204): a not-nil global and box domains are exempt.
	t.Run("gen_ok", listed("npgen_ok.gno", "F", "G", "H"))
}

// flaggedStubs is every shipped `assume` head with its nopanic line, as
// "head\nnopanic[ if C]", keyed the way oracleClauses keys a quote.
func flaggedStubs(mods map[string]string) []string {
	var out []string
	for _, src := range mods {
		lines := strings.Split(src, "\n")
		for i, l := range lines {
			if !strings.HasPrefix(l, "assume ") {
				continue
			}
			for j := i + 1; j < len(lines) && strings.HasPrefix(lines[j], "  "); j++ {
				if f := strings.TrimSpace(lines[j]); f == "nopanic" || strings.HasPrefix(f, "nopanic ") {
					out = append(out, strings.TrimSpace(l)+"\n"+f)
				}
			}
		}
	}
	return out
}

// The speclib gate: every shipped flag has an oracle row that runs it on the
// VM, and no flag sits on a stub that takes a callback.
func TestStubFlagsHaveOracleRows(t *testing.T) {
	mods := shippedModules(t)
	flags := flaggedStubs(mods)
	if len(flags) < 14 {
		t.Fatalf("only %d shipped flags found, so this checks little", len(flags))
	}
	rows := oracleClauses()
	for _, f := range flags {
		if !rows[f] {
			t.Errorf("flag with no oracle row:\n%s", f)
		}
		if head, _, _ := strings.Cut(f, "\n"); strings.Contains(head, "func(") || strings.Contains(head, "CbFn") {
			t.Errorf("flag on a stub that takes a callback:\n%s", f)
		}
	}
	// The gate bites: a new flag with no row, and a flag on Iterate.
	mods["avl/ledger"] += "\nassume func (t *avl.Tree) Iterate(start string, end string, cb avl.IterCbFn) bool\n  nopanic if t != nil\n"
	var missing int
	for _, f := range flaggedStubs(mods) {
		if !rows[f] {
			missing++
		}
	}
	if missing != 1 {
		t.Errorf("an unrowed Iterate flag gave %d misses, want 1", missing)
	}
}

// A box domain whose axiom names another domain's function could contradict
// it, so generatedExempt keeps it refused; its own-only twin is exempt.
func TestGeneratedExemptChecksAxioms(t *testing.T) {
	tr := &translator{extern: map[string]string{
		"boxnamed a": "domain BoxNamed_a {\n  function boxN_a(v: Int): Ref\n  axiom { forall v: Int :: {boxN_a(v)} unboxInt(boxN_a(v)) == v && typeOf(boxN_a(v)) == 7 }\n}\n",
		"boxnamed b": "domain BoxNamed_b {\n  function boxN_b(v: Int): Ref\n  axiom { forall v: Int :: {boxN_b(v)} boxN_b(v) == boxN_a(v) }\n}\n",
	}}
	got := tr.generatedExempt()
	if !got["boxN_a"] || got["boxN_b"] {
		t.Errorf("exempt = %v, want boxN_a only", got)
	}
}
