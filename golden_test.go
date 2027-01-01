package main

import (
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the .vpr files instead of comparing against them")

// TestGolden translates every file under testdata and compares the result
// with the .vpr beside it. No Docker: the backend takes minutes and this
// takes milliseconds, which is the difference between noticing a change in
// the output and finding out about it an hour later.
//
// A change to the .vpr files is a change to what is proved, so it is meant
// to be read in the diff rather than accepted. `go test -update` rewrites
// them once the change is the intended one.
func TestGolden(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping golden fixture sweep in -short mode")
	}
	for _, gno := range gnoFiles(t) {
		t.Run(short(gno), func(t *testing.T) {
			res := cachedTranslate("", gno)
			if res.err != nil {
				t.Fatalf("translate: %v", res.err)
			}
			got := res.vpr
			golden := strings.TrimSuffix(gno, ".gno") + ".vpr"
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("no golden file; run go test -update: %v", err)
			}
			if string(want) != got {
				t.Errorf("output changed:\n%s", firstDiff(string(want), got))
			}
		})
	}
}

// TestRefusalsAreStable pins which files refuse something. A construct
// becoming supported is good news and still has to be recorded here, so
// that one becoming UNsupported cannot pass unnoticed.
func TestRefusalsAreStable(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping refusal fixture sweep in -short mode")
	}
	expected := map[string]int{
		"testdata/bad.gno":          11, // multi-value := over a held array or struct: two checks refuse the array
		"testdata/foreignwrite.gno": 0, // a_Set writes through its pointer arg; the call is a stub, not a refusal

		"corpus/gno.land/p/onbloc/uint256/v0/uint256_cmp.gno":                   1,    // a pure function that is not one return
		"testdata/fault-avlmapptr.gno":                                          1,    // S.a is a *avl.Tree under avl/map, which may alias S.b
		"testdata/fault-arrayassign.gno":                                        25,   // whole-array and whole-struct assignment: the VM detaches
		"testdata/boxresidue.gno":                                               2,    // T242: a whole array into an array field or element a slice may share
		"testdata/usegnospec.gno":                                               6,    // two heap-reading clause calls, four clauses about hidden fields
		"testdata/boxpkgname.gno":                                               2,    // A173: Item{Value any} in any compares recursively through any
		"testdata/fault-funcvalue.gno":                                          1,    // unicode.IsSpace passed as a value
		"testdata/fault-iterwrite.gno":                                          1,    // a callback that writes the tree it walks
		"testdata/directiterwrite.gno":                                          2,    // a callback that removes the tree it walks, directly, which a rule reads
		"testdata/fault-invholder.gno":                                          1,    // Box.u holds the U the invariant is on
		"testdata/fault-linedir/a.gno":                                          2,    // a line directive: both functions refused
		"testdata/fault-invunplaced.gno":                                        1,    // an invariant on Pot, which no exported method receives
		"testdata/fault-refusedstruct.gno":                                      3,    // a field v, and the two fields Sum reads
		"testdata/fault-recover.gno":                                            2,    // recover() in recoverIsNotNil and in recovers
		"testdata/fault-selfcontract.gno":                                       2,    // a named function and a literal where Bump names self
		"testdata/fault-slotaddr.gno":                                           3,    // &b.cb, &hook, and a slot whose type has a pointer method
		"testdata/fault-slotexported.gno":                                       2,    // a slot on an exported field and an exported variable
		"testdata/fault-slotfromslot.gno":                                       4,    // a slot and a parameter bound to Any, stored where Inc is
		"testdata/fault-unresolvedimport.gno":                                   2,    // atall.Register and atall.Limit: no root holds the import
		"testdata/fault-valuerecv.gno":                                          1,    // bump writes the field its copy shares
		"testdata/fault-sugarmap.gno":                                           1,    // a for each over a map: no map form
		"testdata/fault-sugarshadow.gno":                                        1,    // balance(t, a) where the package declares balance
		"testdata/fault-infertwoptrs.gno":                                       1,    // inferTwoPtrs(a, b *T): two pointers of one type
		"testdata/fault-inferstored.gno":                                        1,    // keep = p: stored into package state
		"testdata/fault-inferheld.gno":                                          1,    // a *T the objects tree holds, outside an entry
		"testdata/fault-inferuncontracted.gno":                                  1,    // calls bump, which has no contract
		"testdata/fault-inferreassigned.gno":                                    1,    // q = p: the footprint does not follow the copy
		"testdata/fault-infermethodvalue.gno":                                   1,    // f := p.bump: a method value
		"testdata/floatrefuse.gno":                                              2,    // min and max of floats
		"testdata/ifinitaddr.gno":                                               1,    // = into an addressed struct from a call
		"testdata/initsidecb.gno":                                               2,    // zf, a global func value, handed to an initializer's call, which may also run a method that takes the rule
		"testdata/initsortiface.gno":                                            1,    // sort may run a method of ours before init
		"testdata/resultpair.gno":                                               1,    // `result3` with two results
		"corpus/gno.land/p/aeddi/panictoerr/v0/panictoerr.gno":                  3,    // recover(), revive() (P0-2), and opaque/function-value args
		"corpus/gno.land/p/archive/dom/dom.gno":                                 1,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/demo/gnorkle/feeds/static/v0/feed.gno":               18,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/demo/gnorkle/gnorkle/v0/instance.gno":                9,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/demo/gnorkle/gnorkle/v0/whitelist.gno":               0,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/demo/tests/launderpkg/v0/launderpkg.gno":             2,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/gnoland/blog/v0/blog.gno":                            6,    // a contract-less call may write through an interface/any argument; Blog_Render value receiver (FP-21)
		"corpus/gno.land/p/gnoland/boards/exts/hub/v0/comment.gno":              1,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/gnoland/boards/exts/hub/v0/thread.gno":               1,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/gnoland/boards/exts/permissions/v0/permissions.gno":  45,   // opaque + non-pure method calls + R11 closure/escape checks
		"corpus/gno.land/p/gnoland/boards/v0/post_storage.gno":                  4,   // any and interface{} are one type (FP-47): forgotten whole, not refused
		"corpus/gno.land/p/gnoland/boards/v0/reply.gno":                         0,   // any and interface{} are one type (FP-47): forgotten whole, not refused
		"corpus/gno.land/p/gnoland/boards/v0/storage.gno":                       9,   // any and interface{} are one type (FP-47): forgotten whole, not refused
		"corpus/gno.land/p/gnoland/boards/v0/thread.gno":                        2,   // any and interface{} are one type (FP-47): forgotten whole, not refused
		"corpus/gno.land/p/jaekwon/allowancesender/v0/allowancesender.gno":      8,    // opaque args + chain.Coins copy mutation (R2-2); coins handed to a call (FP-76)
		"corpus/gno.land/p/jefft0/avlhelpers/v0/avlhelpers.gno":                 5,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/jeronimoalbi/expect/v0/boolean.gno":                  0,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/jeronimoalbi/expect/v0/context.gno":                  4,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/jeronimoalbi/expect/v0/error.gno":                    1,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/jeronimoalbi/expect/v0/float.gno":                    0,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/jeronimoalbi/expect/v0/func.gno":                     14,   // recover(), revive() (P0-2), and function-value args
		"corpus/gno.land/p/jeronimoalbi/expect/v0/int.gno":                      0,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/jeronimoalbi/expect/v0/message.gno":                  0,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/jeronimoalbi/expect/v0/string.gno":                   0,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/jeronimoalbi/expect/v0/uint.gno":                     0,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/jeronimoalbi/expect/v0/value.gno":                    20,  // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/jeronimoalbi/message/v0/broker.gno":                  5,    // opaque args + func-value->interface refusal (R11 C-01)
		"corpus/gno.land/p/leon/ctg/v0/converter.gno":                           3,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/moul/addrset/v0/readonly.gno":                        4,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/moul/authz/v0/authz.gno":                             33,   // opaque + non-frame IsCurrent in specs (R9-5); rules naming a hidden field
		"corpus/gno.land/p/moul/md/v0/md.gno":                                   8,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/moul/typeutil/v0/typeutil.gno":                       143,  // opaque + non-pure IsZero in spec (R9-3 F-11B)
		"corpus/gno.land/p/moul/ulist/v0/ulist.gno":                             7,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/nt/avl/rotree/v0/rotree.gno":                         6,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/nt/bptree/list/v0/list.gno":                          19,   // T247: one nested reach is forgotten type-wide now; rules naming a hidden field
		"corpus/gno.land/p/nt/bptree/rotree/v0/rotree.gno":                      5,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/nt/bptree/v0/tree.gno":                               632,  // opaque args + loop/eval-order soundness guards + R12 C-06 loop slice havoc
		"corpus/gno.land/p/mason/md/v0/md.gno":                                  1,    // R13-1: permission on LHS of ==> refused
		"corpus/gno.land/p/nt/commondao/v0/commondao.gno":                       41,   // opaque args + R11/R13 closure/local-struct loop checks
		"corpus/gno.land/p/nt/commondao/v0/commondao_options.gno":               2,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/nt/commondao/v0/proposal_storage.gno":                4,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/nt/commondao/v0/readonly.gno":                        6,    // a contract-less call may write through an interface/any argument; rules naming a hidden field
		"corpus/gno.land/p/nt/commondao/v0/record.gno":                          16,   // a contract-less call may write through an interface/any argument; ReadonlyVotingRecord value receivers (FP-21)
		"corpus/gno.land/p/nt/eip712/v0/eip191.gno":                             1,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/nt/groups/v0/groups.gno":                             0,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/nt/mdalert/v0/mdalert.gno":                           6,    // T247: six nested reaches are forgotten type-wide now
		"corpus/gno.land/p/nt/treasury/v0/render.gno":                           129,  // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/nt/treasury/v0/treasury.gno":                         23,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/nt/uassert/v0/helpers.gno":                           2,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/nt/uassert/v0/uassert.gno":                           49,   // revive() (P0-2) and function-value args
		"corpus/gno.land/p/nt/ufmt/v0/ufmt.gno":                                 323,  // opaque/interface args + R10 reentrancy + R12 C-06 loop slice havoc
		"corpus/gno.land/p/nt/urequire/v0/urequire.gno":                         26,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/onbloc/diff/v0/diff.gno":                             2,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/onbloc/json/v0/buffer.gno":                           2,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/onbloc/json/v0/builder.gno":                          43,   // opaque args + soundness guards (R1-R4)
		"corpus/gno.land/p/onbloc/json/v0/decode.gno":                           278,  // opaque args + soundness guards (R1-R4)
		"corpus/gno.land/p/onbloc/json/v0/encode.gno":                           100, // a Buffer call writes memory the caller may share
		"corpus/gno.land/p/onbloc/json/v0/node.gno":                             75,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/samcrew/piechart/v0/piechart.gno":                    20,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/samcrew/tablesort/v0/render.gno":                     10,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/samcrew/urlfilter/v0/urlfilter.gno":                  6,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/archive/boards/board.gno":                            6,    // opaque + non-pure methods in specs (R9-3 F-11B)
		"corpus/gno.land/r/archive/boards/post.gno":                             1,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/archive/boards/public.gno":                           1,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/archive/boards/render.gno":                           0,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/demo/defi/foo20/foo20.gno":                           1,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/demo/defi/grc20factory/grc20factory.gno":             14,   // re-entry at half share and function-value args
		"corpus/gno.land/r/demo/disperse/util.gno":                              6,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/devrels/events/events.gno":                           3,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/gnoland/boards2/v0/hub.gno":                          35,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/gnoland/boards2/v0/permissions_validators_open.gno":  12,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/gnoland/boards2/v0/public.gno":                       190,  // opaque args + soundness guards (R1-R4)
		"corpus/gno.land/r/gnoland/boards2/v0/public_flag.gno":                  55,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/gnoland/boards2/v0/public_freeze.gno":                18,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/gnoland/boards2/v0/render.gno":                       103,  // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/gnoland/boards2/v0/render_board.gno":                 56,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/gnoland/boards2/v0/render_post.gno":                  257,  // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/gnoland/boards2/v0/render_reply.gno":                 61,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/gnoland/boards2/v0/render_thread.gno":                106,  // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/gnoland/boards2/v0/uris_post.gno":                    30,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/gnoland/ghverify/task.gno":                           1,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/gnoland/wugnot/excerpt/wugnot_ledger.gno":            1,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/gov/dao/excerpt/proxy.gno":                           30,    // opaque args + param-global aliasing guard (R2-1) + outsiders write a handed-out field (FP-88)
		"corpus/gno.land/r/gov/dao/memberstore/v0/memberstore.gno":              4,   // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/sys/namereg/v0/namereg.gno":                          2,   // opaque calls inside loop with quantified invariant
		"corpus/gno.land/r/sys/params/run_submitters.gno":                       3,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/sys/validators/v0/cache.gno":                         0,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/r/sys/validators/v0/proposal.gno":                      15,   // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm1.gno":                                              1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm2.gno":                                              2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm4.gno":                                              3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm5.gno":                                              3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm6.gno":                                              4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm7.gno":                                              5,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_avl0.gno":                                          28,   // non-pure node.Size in spec + F4 pkgRefused forget (R9-3 F-11B); one line more per package variable of the files beside it
		"corpus/tests/zrealm_avl1.gno":                                          37,   // non-pure node.Size in spec + F4 pkgRefused forget (R9-3 F-11B); one line more per package variable of the files beside it
		"corpus/tests/zrealm_b64_encode_dst.gno":                                1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_borrow0.gno":                                       2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_borrow0a.gno":                                      3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_borrow1.gno":                                       2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_borrow1a.gno":                                      2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_borrow1b.gno":                                      2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_borrow2.gno":                                       2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_borrow2a.gno":                                      2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crosspanic0.gno":                                   4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm10.gno":                                  3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm11.gno":                                  36,   // a contract-less call may write through an interface/any argument; literal slot checks (FP-19)
		"corpus/tests/zrealm_cross1_removed.gno":                                1,    // R13-7: undefined identifier cross1 refused
		"corpus/tests/zrealm_crossrealm12.gno":                                  10,    // opaque iface arg + R13-7 undefined identifier unsafe + literal slot check (FP-19)
		"corpus/tests/zrealm_crossrealm13.gno":                                  3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm13a.gno":                                 3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm13a_cur.gno":                             3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm17b.gno":                                 4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm26.gno":                                  3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm27.gno":                                  3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm28.gno":                                  4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm29.gno":                                  3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm31.gno":                                  4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm34.gno":                                  3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm35.gno":                                  7,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm37.gno":                                  5,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm4.gno":                                   3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm5.gno":                                   1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm7.gno":                                   3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm8.gno":                                   3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_crossrealm9.gno":                                   1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_cur_persist_closure.gno":                           1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_cur_persist_struct.gno":                            1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_cur_persist_var.gno":                               1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_cur_smoke.gno":                                     1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_databyte0.gno":                                     2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_defer_method1.gno":                                 1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_defer_method_outer_recover.gno":                    1,    // recover() and println opaque arg (P0-2)
		"corpus/tests/zrealm_example.gno":                                       2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_j_otherniltypes.gno":                       2,    // a function value has no type tag and no known target
		"corpus/tests/zrealm_launder_m_pstamp_recv.gno":                         2,    // a contract-less call may write through an interface/any argument; a library start value's method
		"corpus/tests/zrealm_launder_pdata_ptr_deref.gno":                       1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_bare_embed.gno":                      1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_composites.gno":                      5,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_construct.gno":                       1,    // a contract-less call may write through an interface/any argument
		"corpus/gno.land/p/demo/tests/launderattack/v0/launderattack.gno": 1, // a pointer converted to another type
		"corpus/tests/zrealm_launder_g_typepun.gno": 1, // a pointer converted to another type
		"corpus/tests/zrealm_launder_rdata_conv_anon_chain.gno": 2, // a pointer converted to another type
		"corpus/tests/zrealm_launder_rdata_conv_anon_struct.gno": 1, // a pointer converted to another type
		"corpus/tests/zrealm_launder_rdata_conv_bare_pun.gno": 1, // a pointer converted to another type
		"corpus/tests/zrealm_launder_rdata_conv_ptr_chain.gno": 1, // a pointer converted to another type
		"corpus/tests/zrealm_launder_rdata_typepun.gno": 1, // a pointer converted to another type
		"corpus/tests/zrealm_launder_rdata_conv_embed_pun.gno":                  2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_conv_iface_box.gno":                  1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_conv_slice_same_underlying.gno":      1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_conv_subslice.gno":                   2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_conv_val_then_addr.gno":              5,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_embed_p.gno":                         1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_exotic.gno":                          4,    // whole-struct assign in a literal (FP-90); a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_iface.gno":                           3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_mv_apply_trampoline.gno":             0,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_mv_attacker_stored_mv.gno":           2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_mv_higher_order_chain.gno":           4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_mv_immhook_apply.gno":                3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_mv_method_expr.gno":                  4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_mv_method_value.gno":                 3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_mv_plainhook_apply.gno":              3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_mv_stored_bound_mv.gno":              3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_mv_stored_iface.gno":                 4,    // T247 + R11 func-value->interface refusal (C-01)
		"corpus/tests/zrealm_launder_rdata_mv_tamper_punned_mv.gno":             3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_pdr_attacker_defer.gno":              1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_pdr_multilevel.gno":                  2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_pdr_p_defer_apply.gno":               2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_pdr_p_panic.gno":                     3,    // recover(), func value, and println opaque arg (P0-2)
		"corpus/tests/zrealm_launder_rdata_pdr_p_recover_pfn.gno":               4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_pdr_recover_retry.gno":               1,    // recover() and println opaque arg (P0-2)
		"corpus/tests/zrealm_launder_rdata_pdr_repanic.gno":                     4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_pdr_victim_recover.gno":              2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_ptrfield_p.gno":                      2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_launder_rdata_valfield_p.gno":                      1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_listbyte_append0.gno":                              1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_map1.gno":                                          4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_map2.gno":                                          4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_map3.gno":                                          4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_map4.gno":                                          0,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_map4a.gno":                                         0,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_map5.gno":                                          0,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_mapnil.gno":                                        0,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_method_iface.gno":                                  11,    // a contract-less call may write through an interface/any argument; one line more per package variable of the files beside it
		"corpus/tests/zrealm_natbind0.gno":                                      26,   // opaque args + R11 recursive local havoc (C-04); one line more per package variable of the files beside it
		"corpus/tests/zrealm_p_attacker_via_iface_filetest.gno":                 4,    // unnamed-type calls; println, unresolved in a _filetest.gno
		"corpus/tests/zrealm_p_convert_readonly_ok_filetest.gno":                2,    // unsupported call target and selector needs type info
		"corpus/tests/zrealm_r_stored_in_caller_filetest.gno":                   3,    // an unnamed-type call; println, unresolved in a _filetest.gno
		"corpus/tests/zrealm_readonly_recv_method.gno":                          1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_ref2.gno":                                          2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_ref3.gno":                                          13,    // &x and println dynamic opaque args (P0-2); one line more per package variable of the files beside it
		"corpus/tests/zrealm_ref4.gno":                                          2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_ref5.gno":                                          2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_ref6.gno":                                          4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_ref7.gno":                                          3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_runtimeerror.gno":                                  12,    // a contract-less call may write through an interface/any argument; one line more per package variable of the files beside it
		"corpus/tests/zrealm_slice0.gno":                                        6,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_slice1.gno":                                        3,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_slice2.gno":                                        5,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_slice3.gno":                                        2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_std4.gno":                                          2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_std5.gno":                                          2,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_stdlib_global_write.gno":                           4,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_stdlib_ref.gno":                                    3,    // opaque args + R11 escape tracking (C-11)
		"corpus/tests/zrealm_sub_persist.gno":                                   1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_sub_validation.gno":                                1,    // recover() and println opaque arg (P0-2)
		"corpus/tests/zrealm_v2_construction_composite_fail.gno":                1,    // a contract-less call may write through an interface/any argument
		"corpus/tests/zrealm_v2_construction_new_fail.gno":                      1,    // a contract-less call may write through an interface/any argument
		"testdata/att_iface.gno":                                                7,    // a contract-less call may write through its interface/any argument
		"testdata/fault-fieldaddr.gno":                                          1,    // taking the address of a field of a foreign struct is unsupported
		"testdata/fieldaddr.gno":                                                1,    // T242: a whole struct into a struct whose field address is taken
		"testdata/heaparray.gno":                                                4,    // T242: a whole struct into a struct holding an array a slice may share
		"testdata/fault-swapmap.gno":                                            1,    // a simultaneous assignment to a map entry is unsupported
		"corpus/gno.land/p/gnoland/boards/exts/permissions/v0/options.gno":      0,    // a contract-less call may write through its any argument, whose reach the model cannot boun
		"corpus/gno.land/p/nt/grc721/enumerable/v0/token.gno":                   14,   // non-pure methods in standalone specs (R9-3 F-11B)
		"corpus/gno.land/p/nt/grc721/metadata/v0/token.gno":                     11,   // non-pure methods in standalone specs (R9-3 F-11B)
		"corpus/gno.land/p/nt/grc721/royalty/v0/token.gno":                      9,    // non-pure methods in standalone specs (R9-3 F-11B)
		"corpus/gno.land/p/nt/treasury/v0/banker_grc20.gno":                     4,    // a contract-less call may write through its error argument, whose reach the model cannot bo
		"corpus/gno.land/r/gnoland/boards2/v0/boards.gno":                       23,   // opaque args + soundness guards (R1-R4)
		"corpus/gno.land/r/gnoland/boards2/v0/permissions.gno":                  10,   // a contract-less call may write through its permissions_Option argument, whose reach the mo
		"corpus/gno.land/r/gnoland/boards2/v0/public_ban.gno":                   18,   // a contract-less call may write through its interface{} argument, whose reach the model can
		"corpus/gno.land/r/gnoland/boards2/v0/public_invite.gno":                42,   // a contract-less call may write through its interface{} argument, whose reach the model can
		"corpus/gno.land/r/gnoland/boards2/v0/public_lock.gno":                  1,    // a contract-less call may write through its interface{} argument, whose reach the model can
		"corpus/gno.land/r/gnoland/coins/coins.gno":                             15,   // +1 R6-2 F-11: coinsort.Sort(chain.Coins) refused while validCoins is pure
		"corpus/gno.land/r/gnoland/ghverify/contract.gno":                       2,    // a file of the package is not in the run, so no invariant is kept; an unnamed function value
		"corpus/gno.land/r/gnoland/home" + "/home.gno":                          0,    // a contract-less call may write through its func() string argument, whose reach the model c
		"corpus/gno.land/r/gnops/valopers/valopers.gno":                         42,   // a contract-less call may write through its any argument, whose reach the model cannot boun
		"corpus/gno.land/r/gov/dao/treasury/v0/treasury.gno":                    6,    // init func-lit escape + param-global aliasing + R12 C-06 loop slice havoc
		"corpus/tests/zrealm_crossrealm30.gno":                                  3,    // a contract-less call may write through its any argument, whose reach the model cannot boun
		"corpus/tests/zrealm_crossrealm30b.gno":                                 3,    // a contract-less call may write through its any argument, whose reach the model cannot boun
		"corpus/tests/zrealm_crossrealm30c.gno":                                 3,    // a contract-less call may write through its any argument, whose reach the model cannot boun
		"corpus/tests/zrealm_crossrealm30d.gno":                                 1,    // a contract-less call may write through its any argument, whose reach the model cannot boun
		"testdata/escape.gno":                                                   1,    // a contract-less call may write through its mux_HandlerFunc argument, whose reach the model
		"testdata/escapeheld.gno":                                               1,    // a contract-less call may write through its mux_HandlerFunc argument, whose reach the model
		"testdata/escroute1.gno":                                                0,    // a contract-less call may write through its mux_HandlerFunc argument, whose reach the model
		"testdata/escroute2.gno":                                                1,    // a contract-less call may write through its mux_HandlerFunc argument, whose reach the model
		"testdata/escroute3.gno":                                                1,    // a contract-less call may write through its mux_HandlerFunc argument, whose reach the model
		"testdata/escroute4.gno":                                                1,    // a contract-less call may write through its mux_HandlerFunc argument, whose reach the model
		"testdata/refusedentry.gno":                                             1,    // recover() is unsupported in Bad: a recovered panic returns through a path the model cuts
		"testdata/refusedentry2.gno":                                            1,    // recover() is unsupported in Bad: a recovered panic returns through a path the model cuts
		"corpus/gno.land/p/jeronimoalbi/pager/v0/pager.gno":                     1,    // T220: an opaque call reaches a self-referring type
		"corpus/gno.land/p/moul/mdtable/v0/mdtable.gno":                         0,   // T220: an opaque call reaches a self-referring type
		"corpus/gno.land/p/nt/bylaws/v0/patch.gno":                              10,   // T220: an opaque call reaches a self-referring type
		"corpus/gno.land/p/nt/eip712/v0/encodetype.gno":                         3,    // T220 + T239 + R13-1: permission inside || refused
		"corpus/gno.land/p/nt/markdown/foreign/v0/foreign.gno":                  6,    // R12/R13: re-entering strings.Builder call in loop over mutable slice
		"corpus/gno.land/p/nt/markdown/sanitize/v0/sanitize.gno":                0,   // T220: an opaque call reaches a self-referring type
		"corpus/gno.land/p/nt/mux/v0/helpers.gno":                               0,    // T220: an opaque call reaches a self-referring type
		"corpus/gno.land/p/nt/mux/v0/response.gno":                              0,    // T220: an opaque call reaches a self-referring type
		"corpus/gno.land/p/nt/mux/v0/router.gno":                                15,   // T220 + R11 escape/closure tracking (R12 removes dup opaque walkLocalHeap)
		"corpus/gno.land/p/sunspirit/md/v0/md.gno":                              0,   // T220: an opaque call reaches a self-referring type
		"corpus/gno.land/p/sunspirit/table/v0/table.gno":                        3,    // T220: an opaque call reaches a self-referring type
		"corpus/gno.land/r/nt/commondao/v0/execute/commondao_execute.gno":               0,    // T220: an opaque call reaches a self-referring type
		"corpus/gno.land/r/nt/commondao/v0/commondao_latch.gno":                 0,    // T220: an opaque call reaches a self-referring type
		"corpus/gno.land/r/sys/validators/v0/validators.gno":                    3,    // R12/R13: re-entering strings.Builder call in loop over mutable slice
		"corpus/gno.land/r/sys/validators/v2/poc.gno":                           7,    // T220: an opaque call reaches a self-referring type
		"testdata/callback.gno":                                                 0,    // T220: an opaque call reaches a self-referring type
		"testdata/cyc1.gno":                                                     0,    // T220: an opaque call reaches a self-referring type
		"testdata/cyc10.gno":                                                    0,    // T220: an opaque call reaches a self-referring type
		"testdata/cyc2.gno":                                                     0,    // T220: an opaque call reaches a self-referring type
		"testdata/cyc3.gno":                                                     0,    // T220: an opaque call reaches a self-referring type
		"testdata/cyc4.gno":                                                     0,    // T220: an opaque call reaches a self-referring type
		"testdata/cyc9.gno":                                                     0,    // T220: an opaque call reaches a self-referring type
		"testdata/fnv3.gno":                                                     2,    // T220: an opaque call reaches a self-referring type
		"testdata/fnv4.gno":                                                     0,    // T220: an opaque call reaches a self-referring type
		"corpus/gno.land/p/demo/gnorkle/ingesters/single/v0/ingester.gno":       0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/demo/gnorkle/storage/simple/v0/storage.gno":          0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/gnoland/boards/v0/board.gno":                         0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/gnoland/boards/v0/flag_storage.gno":                  2,    // any and interface{} are one type (FP-47): forgotten whole, not refused
		"corpus/gno.land/p/gnoland/boards/v0/post.gno":                          1,    // non-pure SummaryOf in spec (R9-3 F-11B)
		"corpus/gno.land/p/gnoland/boards/v0/repost_storage.gno":                0,    // any and interface{} are one type (FP-47): forgotten whole, not refused
		"corpus/gno.land/p/jeronimoalbi/mdform/v0/mdform.gno":                   0,   // T228: opaque-call forget refusals
		"corpus/gno.land/p/moul/dynreplacer/v0/dynreplacer.gno":                 1,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/moul/realmpath/v0/realmpath.gno":                     1,    // non-pure PathParts in spec (R9-3 F-11B)
		"corpus/gno.land/p/nt/accesscontrol/v0/accesscontrol.gno":               0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/addrset/v0/addrset.gno":                           0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/avl/pager/v0/pager.gno":                           17,   // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/bptree/pager/v0/pager.gno":                        17,   // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/bylaws/v0/bylaws.gno":                             3,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/cford32/v0/cford32.gno":                           10,   // T228 + R11 recursive local havoc (R12 removes dup opaque walkLocalHeap)
		"corpus/gno.land/r/sys/names/verifier.gno":                              2,    // a rule naming a hidden field, in a ghost declaration
		"corpus/gno.land/p/nt/commondao/v0/proposal.gno":                        4,    // T228: opaque-call forget refusals; rules naming a hidden field
		"corpus/gno.land/p/nt/eip712/v0/domain.gno":                             0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/eip712/v0/encode.gno":                             8,    // T228 + R13-1: permission inside || refused
		"corpus/gno.land/p/nt/fixed/v0/convert.gno":                             0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/fqname/v0/fqname.gno":                             0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/grc20/v0/ledger.gno":                              0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/grc721/v0/ledger.gno":                             30,   // opaque-call forget + >1 perm over-grant guard (R1-R2)
		"corpus/gno.land/p/nt/grc721/v0/tellers.gno":                            19,   // T228 + R11 soundness checks (R12 removes dup opaque walkLocalHeap)
		"corpus/gno.land/p/nt/merkleproof/v0/distributor.gno":                   7,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/merkleproof/v0/merkleproof.gno":                   22,   // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/ownable/exts/authorizable/v0/authorizable.gno":    0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/ownable/v0/ownable.gno":                           0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/ownable/v0/ownable_excerpt.gno":                   0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/ownable2step/v0/ownable2step.gno":                 0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/pausable/v0/pausable.gno":                         18,   // T239: the contract reads Owned, which no declaration emits
		"corpus/gno.land/p/nt/poa/v0/poa.gno":                                   0,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/nt/svg/v0/svg.gno":                                   14,   // T228 + R13-1: permission inside || refused
		"corpus/gno.land/p/nt/treasury/v0/banker_coins.gno":                     4,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/onbloc/int256/v0/arithmetic.gno":                     6,    // non-pure sibling IsZero in standalone spec (R9-3 F-11B)
		"corpus/gno.land/p/onbloc/int256/v0/cmp.gno":                            6,    // non-pure sibling Eq/Sign/Cmp in standalone spec (R9-3 F-11B)
		"corpus/gno.land/p/onbloc/int256/v0/int256.gno":                         1,    // non-pure IsZero in standalone spec (R9-3 F-11B)
		"corpus/gno.land/p/onbloc/json/v0/escape.gno":                           36,   // T228: opaque-call forget refusals
		"corpus/gno.land/p/onbloc/json/v0/indent.gno":                           75, // a Buffer call in a loop with a quantified invariant
		"corpus/gno.land/p/onbloc/json/v0/parser.gno":                           1,    // T228: opaque-call forget refusals
		"corpus/gno.land/p/onbloc/json/v0/path.gno":                             89,  // T228: opaque-call forget refusals
		"corpus/gno.land/r/demo/defi/atomicswap/atomicswap.gno":                 12,   // T228 + R13-2: escaping func literal under objects invariant refused; a walk whose callback calls out
		"corpus/gno.land/r/demo/disperse/disperse.gno":                          7,    // opaque-call forget + chain.Coins element mutation guard (R2-2)
		"corpus/gno.land/r/demo/games/shifumi/shifumi.gno":                      0,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/devrels/events/render.gno":                           12,   // T228: opaque-call forget refusals
		"corpus/gno.land/r/docs/registry/registry.gno":                          10,   // T228: opaque-call forget refusals; a walk whose callback calls out
		"corpus/gno.land/r/gnoland/boards2/v0/flag.gno":                         4,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/gnoland/boards2/v0/format.gno":                       3,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/gnoland/boards2/v0/permissions_validators_basic.gno": 6,   // T228: opaque-call forget refusals
		"corpus/gno.land/r/gnoland/boards2/v0/uris_board.gno":                   9,   // T228: opaque-call forget refusals
		"corpus/gno.land/r/gnops/valopers/admin.gno":                            8,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/gnops/valopers/init.gno":                             3,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/gnops/valopers/proposal/proposal.gno":                0,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/gov/dao/impl/v0/govdao.gno":                          24,   // refused bodiless pure func statusOf + param-global aliasing + R12 opaque dedup
		"corpus/gno.land/r/nt/commondao/v0/realm.gno":                           21,   // refused bodiless pure func membersOwner + invariant callers
		"corpus/gno.land/r/nt/grc20reg/v0/grc20reg.gno":                         16,   // T228: opaque-call forget refusals; a walk whose callback calls out
		"corpus/gno.land/r/sys/cla/admin.gno":                                   1,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/sys/cla/cla.gno":                                     0,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/sys/cla/render.gno":                                  0,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/sys/params/delegate.gno":                             2,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/sys/params/fee_collector.gno":                        0,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/sys/params/halt.gno":                                 1,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/sys/params/params.gno":                               2,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/sys/params/unlock.gno":                               0,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/sys/params/valset.gno":                               3,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/sys/txfees/render.gno":                               0,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/sys/users/store.gno":                                 10,   // opaque-call forget + param-global aliasing guards (R2-1)
		"corpus/gno.land/r/sys/validators/v2/init.gno":                          0,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/sys/validators/v2/validators.gno":                    2,    // R12 C-06: re-entering call in loop over mutable slice
		"corpus/tests/zrealm_cross_closurecap.gno":                              0,    // T228: opaque-call forget refusals
		"corpus/tests/zrealm_cross_closuresib.gno":                              0,    // T228: opaque-call forget refusals
		"corpus/tests/zrealm_cross_defer.gno":                                   0,    // T228: opaque-call forget refusals
		"corpus/tests/zrealm_cross_defercross.gno":                              0,    // T228: opaque-call forget refusals
		"corpus/tests/zrealm_cross_ifacestale.gno":                              0,    // T228: opaque-call forget refusals
		"corpus/tests/zrealm_crossrealm18.gno":                                  0,    // T228: opaque-call forget refusals
		"corpus/tests/zrealm_crossrealm18b.gno":                                 0,    // T228: opaque-call forget refusals
		"corpus/tests/zrealm_crossrealm18c.gno":                                 0,    // T228: opaque-call forget refusals
		"corpus/tests/zrealm_crossrealm31a.gno":                                 0,    // T228: opaque-call forget refusals
		"corpus/tests/zrealm_launder_rdata_pdr_p_recover.gno":                   2,    // T228: opaque-call forget refusals
		"corpus/tests/zrealm_sub_banker.gno":                                    1,    // recover() and println opaque arg (P0-2)
		"corpus/tests/zrealm_sub_derive_reject.gno":                             1,    // recover() and println opaque arg (P0-2)
		"examples/checkpoint_votes.gno":                                         0,    // T228: opaque-call forget refusals
		"testdata/badlatchalias.gno":                                            0,    // T228: opaque-call forget refusals
		"testdata/opq/latch9.gno": 1, // a function that owes something is used as a value (FP-270)
		"testdata/opq/latchpre.gno": 1, // a method that owes something is run by a library (FP-270)
		"testdata/opq/latch6.gno": 1, // the latch is written from outside the file, so it is not upheld
		"testdata/opq/latchsib10/a.gno": 1, // the latch is written from outside the file, so it is not upheld
		"testdata/opq/latchsib3/a.gno": 1, // the latch is written from outside the file, so it is not upheld
		"testdata/opq/latchsib5/a.gno": 1, // the latch is written from outside the file, so it is not upheld
		"testdata/opq/sib1/a.gno": 1, // the latch is written from outside the file, so it is not upheld
		"testdata/boxedlocal.gno":                                               4,    // opaque-call forget; multi-value := over a held array (two checks) or struct
		"testdata/crosslit_bad.gno":                                             2,    // T228: opaque-call forget refusals
		"testdata/fitnamed.gno":                                                 0,    // T228: opaque-call forget refusals
		"testdata/guarded.gno":                                                  0,    // T228: opaque-call forget refusals
		"testdata/held_objects_bad.gno":                                         0,    // T228: opaque-call forget refusals
		"testdata/infer.gno":                                                    0,    // T228: opaque-call forget refusals
		"testdata/infer_old.gno":                                                0,    // T228: opaque-call forget refusals
		"testdata/latchalias.gno":                                               0,    // T228: opaque-call forget refusals
		"testdata/objects.gno":                                                  0,    // T228: opaque-call forget refusals
		"testdata/opaque.gno":                                                   6,    // T228: opaque-call forget refusals
		"testdata/reentrancy.gno":                                               0,    // T228: opaque-call forget refusals
		"testdata/sugar.gno":                                                    0,    // T228: opaque-call forget refusals
		"testdata/sugar_old.gno":                                                0,    // T228: opaque-call forget refusals
		"testdata/valuefield.gno":                                               0,    // T228: opaque-call forget refusals
		"corpus/gno.land/r/gov/dao/init/v0/init.gno":                            7,    // T228: opaque-call forget refusals (reference temporaries)
		"corpus/gno.land/r/gov/dao/loader/v0/loader.gno":                        2,    // T228: opaque-call forget refusals (reference temporaries)
		"corpus/tests/zrealm_crossrealm14.gno":                                  35,   // T228: opaque-call forget refusals (reference temporaries)
		"corpus/gno.land/p/nt/mux/v0/request.gno":                               0,    // T228 round 6: opaque-call forget refusals
		"corpus/gno.land/r/sys/params/render.gno":                               3,    // T228 round 6: opaque-call forget refusals
		"corpus/gno.land/r/sys/validators/v2/gnosdk.gno":                        0,    // T228 round 6: opaque-call forget refusals
		"testdata/att_arr1.gno":                                                 1,    // T228 round 6: opaque-call forget refusals
		"corpus/gno.land/p/demo/tests/p_crossrealm/v0/p_crossrealm.gno":         1,    // non-frame IsCurrent in spec (R9-5)
		"corpus/gno.land/p/demo/tests/subtests/v0/subtests.gno":                 1,    // non-frame IsCurrent in spec (R9-5)
		"corpus/gno.land/p/nt/nestedpkg/v0/nestedpkg.gno":                       6,    // non-frame IsCurrent in specs (R9-5)
		"corpus/gno.land/p/nt/bptree/v0/node.gno":                               1,    // T229: interface method calls and deferred calls are opaque
		"corpus/gno.land/p/nt/testutils/v0/access.gno":                          0,    // T229: interface method calls and deferred calls are opaque
		"corpus/tests/zrealm_cross_iface.gno":                                   0,    // T229: interface method calls and deferred calls are opaque
		"testdata/embedding.gno":                                                0,    // T229: interface method calls and deferred calls are opaque
		"testdata/opq/iv_unres.gno":                                             1,    // T324: a failed import's invalid type is still refused (empty-body write() translates since 11c5be4)
		"testdata/valueiface.gno":                                               0,    // T229: interface method calls and deferred calls are opaque
		"corpus/tests/zrealm_crossrealm15.gno":                                  0,    // T223: opaque-call forget refusals
		"corpus/tests/zrealm_crossrealm15b.gno":                                 0,    // T223: opaque-call forget refusals
		"corpus/tests/zrealm_crossrealm16.gno":                                  0,    // T223: opaque-call forget refusals
		"corpus/tests/zrealm_crossrealm16b.gno":                                 0,    // T223: opaque-call forget refusals
		"corpus/tests/zrealm_crossrealm17.gno":                                  0,    // T223: opaque-call forget refusals
		"corpus/tests/zrealm_crossrealm17c.gno":                                 0,    // T223: opaque-call forget refusals
		"corpus/tests/zrealm_crossrealm21.gno":                                  0,    // T223: opaque-call forget refusals
		"testdata/opq/anyu1.gno":                                                4,    // T228: an opaque call through any
		"testdata/opq/defercond2.gno":                                           1,    // a defer inside a loop is unsupported
		"testdata/opq/defergoto1.gno":                                           2,    // a defer inside a loop is unsupported
		"testdata/opq/defernest1.gno":                                           2,    // a defer inside a deferred function literal is unsupported
		"testdata/opq/defernest2.gno":                                           3,    // a defer inside a deferred function literal is unsupported
		"testdata/opq/e02.gno":                                                  1,    // whose reach the model cannot bound
		"testdata/opq/loop2.gno":                                                1,    // T239: a return inside an opaque loop
		"testdata/opq/loopret2.gno":                                             2,    // T239: a return inside an opaque loop
		"testdata/opq/mname1.gno":                                               0,    // T203: the collision is one prover line, not a refusal
		"testdata/opq/nr_conv.gno":                                              3,    // T247: the pointer-to-array conversion index is unsupported
		"testdata/opq/nr_float.gno":                                             0,    // T247: a *float64 cell does not exist; the reach stays refused
		"testdata/valuesweep.gno":                                               0,    // time.Time auto-loads std/time module; value-only types stay opaque ADT globals
		"testdata/opq/mname2.gno":                                               0,    // T203: the collision is one prover line, not a refusal
		"testdata/opq/mname3.gno":                                               0,    // T203: the collision is one prover line, not a refusal
		"testdata/opq/p11.gno":                                                  1,    // the loop does not see the pointer it writes
		"testdata/opq/q253half.gno":                                             1,    // the dynamic forget takes it; the opaque copy is dropped
		"testdata/opq/q254inv.gno":                                              1,    // T254: an opaque call in a loop with a quantified invariant
		"testdata/opq/q254invparen.gno":                                         1,    // T254 fix: parenthesized bound variable in the invariant
		"testdata/opq/q254invparenterm.gno":                                     1,    // T254 fix: parenthesized bound variable in the term
		"testdata/opq/q254invcond.gno":                                          1,    // T254 fix: opaque call in the loop condition
		"testdata/opq/q254invparen2.gno":                                        1,    // T254 fix2: nested parentheses around the bound variable
		"testdata/opq/q254range.gno":                                            1,    // T254 fix2: auto range invariant carries the quantified permission
		"testdata/opq/q254invacc.gno":                                           1,    // T254 fix2: acc((aloc(...))) hides the permission
		"testdata/opq/q254bare.gno":                                             1,    // T254 fix2: a bare index formerly snapshotted
		"testdata/opq/q254rangeinv.gno":                                         1,    // T254 fix2: authored relative invariant on a range loop
		"testdata/opq/q254map.gno":                                              1,    // T254 fix3: map range with a quantified invariant and an opaque call
		"testdata/opq/q254split.gno":                                            1,    // T254 fix4: for invariant split over continuation lines
		"testdata/opq/q254splitrange.gno":                                       1,    // T254 fix4: range invariant split over continuation lines
		"testdata/opq/q254splitmap.gno":                                         1,    // T254 fix4: map range invariant split over continuation lines
		"testdata/opq/q254splitacc.gno":                                         1,    // T254 fix5: acc split from its argument over continuation lines
		"testdata/opq/q254splitaccrange.gno":                                    1,    // T254 fix5: range invariant with acc split from its argument
		"testdata/opq/q254splitaccmap.gno":                                      1,    // T254 fix5: map range invariant with acc split from its argument
		"testdata/opq/q254global.gno":                                           1,    // T254 fix4: quantified permission only from the globals clause
		"testdata/opq/q254alocsp.gno":                                           1,    // T254 fix6: `aloc (` spacing hides the permission
		"testdata/opq/q254elemsp.gno":                                           1,    // T254 fix6: `. elem_Int` spacing hides the permission
		"testdata/opq/q254reqonly.gno":                                          1,    // T254 fix6: quantified element permission only in requires
		"testdata/opq/r07.gno":                                                  1,    // recover() is unsupported
		"testdata/opq/r08.gno":                                                  1,    // recover() is unsupported
		"testdata/opq/r10.gno":                                                  1,    // recover() is unsupported
		"testdata/opq/seal4.gno":                                                0,    // whose reach the model cannot bound
		"testdata/opq/wand1.gno":                                                1,    // magic wands are unsupported
		"corpus/gno.land/r/sys/namereg/v0/preregister.gno":                      1,    // T254 fix2: a range loop with a quantified invariant and an opaque call
		"corpus/tests/zrealm_strconv_ftoa_rcaller.gno":                          1,    // T254 fix2: a range loop with a quantified invariant and an opaque call
		"corpus/gno.land/p/moul/txlink/v0/txlink.gno":                           5,    // T254 fix6: the loop-depth rule refuses a quantified forget inside a loop
		"testdata/opq/q253loop.gno":                                             1,    // T254 fix6: the loop-depth rule refuses a quantified forget inside a loop
		// T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_crossrealm36.gno":                      6, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_crossrealm38.gno":                      2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_crossrealm4b.gno":                      5, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_cur_chain.gno":                         2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_cur_classify.gno":                      2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_cur_eoa.gno":                           2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_cur_init.gno":                          2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_cur_method.gno":                        4, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_cur_parity.gno":                        4, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_defer_method_nil.gno":                  2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_hiv_real_rejected.gno":                 2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_hiv_unreal_borrow.gno":                 2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_initctx.gno":                           2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_iscurrent.gno":                         2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_launder_a_value_copy.gno":              2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_launder_c_pmethod.gno":                 2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_launder_o_pstamp_closure.gno":          3, // T234a: IsCurrent in a crossing function's contract is refused; a kept literal that writes its caller's object
		"corpus/tests/zrealm_launder_pdata_value_copy.gno":          2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_launder_rdata_l_anyparam.gno":          2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_launder_rdata_mv_returned_closure.gno": 2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_map0.gno":                              2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_natbind1.gno":                          11, // T234a: IsCurrent in a crossing function's contract is refused; one line more per package variable of the files beside it
		"corpus/tests/zrealm_panic.gno":                             2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_readonly_recv_method_val.gno":          2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_ref0.gno":                              2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_ref1.gno":                              2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_seal_embed.gno":                        2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_seal_embed_ptr.gno":                    2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_seal_embed_runtime.gno":                2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_seal_realm.gno":                        2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_std0.gno":                              2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_std3.gno":                              2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_sub0.gno":                              2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_sub1.gno":                              4, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_sub2.gno":                              2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_sub_foreign.gno":                       4, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_sub_foreign_present.gno":               2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_sub_nested.gno":                        3, // T234a IsCurrent + recover() + println opaque arg (P0-2)
		"corpus/tests/zrealm_sub_stale.gno":                         7, // T234a IsCurrent + recover() + println opaque arg (P0-2)
		"corpus/tests/var_initorder_crossfn.gno":                    1, // unresolved filetests/extern import
		"corpus/tests/zrealm0.gno":                                  22, // println dynamic opaque args (P0-2); one line more per package variable of the files beside it
		"corpus/tests/zrealm_crossrealm25a.gno":                     6, // println dynamic opaque args (P0-2)
		"corpus/tests/zrealm_tests0.gno":                            2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_testutils0.gno":                        2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_v2_foreign_mutate_unreal_bytes.gno":    2, // T234a: IsCurrent in a crossing function's contract is refused
		"corpus/tests/zrealm_method_expr_unexported.gno":           1, // a method expression on another package's type; the VM rejects it too
		// a function value with no static target handed to a contract-less call
		"corpus/gno.land/p/leon/coinsort/v0/coinsort.gno":    1,
		"corpus/tests/zrealm_launder_rdata_conv_funcptr.gno": 1,
		"corpus/tests/zrealm_launder_k_sliceparam.gno":       1, // a library writes what it was handed to keep, another realm's object
		"testdata/fnarg4.gno":                                1,
		"testdata/fnarg7.gno":                                1,
		"testdata/nest1.gno":                                 4,
		"testdata/nest2.gno":                                 2,
		"testdata/opq/a05.gno":                               1,
		"testdata/opq/d01.gno":                               1,
		"testdata/opq/d04.gno":                               1,
		"testdata/opq/iface1.gno":                            1,
		"testdata/opq/iface2.gno":                            1,
		"testdata/opq/iface3.gno":                            1,
		"testdata/opq/iface4.gno":                            1,
		"testdata/opq/iface5.gno":                            1,
		"testdata/opq/iface6.gno":                            1,
		"testdata/opq/r06.gno":                               1,
		"corpus/tests/zrealm_cross_copydefer.gno":                              1, // returning G from a function with a defer is unsupported: the Gno VM copies a struct or
		"corpus/tests/zrealm_cur_addr.gno":                                     1, // storing the realm value cur.Previous(...) in *p: realm values are ephemeral ("cannot
		"corpus/tests/zrealm_cur_addr_arg.gno":                                 2, // storing the realm value v in *p: realm values are ephemeral ("cannot persist realm
		"corpus/tests/zrealm_cur_decl_import_implicit.gno":                     2, // import filetests/extern/cur not found: there is no declaration of Previous to call
		"corpus/tests/zrealm_cur_decl_local.gno":                               1, // unsupported statement *gnolang.BlockStmt
		"corpus/tests/zrealm_cur_decl_type_local.gno":                          1, // unsupported declaration *gnolang.TypeDecl
		"corpus/tests/zrealm_cur_defer.gno":                                    1, // a deferred call's argument fval.lit1_env_cur is unsupported: its type is not known
		"corpus/tests/zrealm_cur_defer_legal.gno":                              3, // defer f is unsupported: it is a function value, which may call recover, and then this
		"corpus/tests/zrealm_cur_legal.gno":                                    2, // cannot cur-call c.Do: a crossing function of an unknown realm called with the caller's
		"corpus/tests/zrealm_cur_method_expr.gno":                              1, // cannot cur-call g: a crossing function of an unknown realm called with the caller's cur
		"corpus/tests/zrealm_cur_method_legal.gno":                             1, // cannot cur-call i.inner: a crossing function of an unknown realm called with the
		"corpus/tests/zrealm_cur_other_legal.gno":                              1, // storing the realm value r in pkgRealm: realm values are ephemeral ("cannot persist
		"corpus/tests/zrealm_cur_shadow.gno":                                   1, // unsupported statement *gnolang.BlockStmt
		"corpus/tests/zrealm_cur_shadow_call.gno":                              1, // unsupported statement *gnolang.BlockStmt
		"corpus/tests/zrealm_curcall_indirect_external.gno":                    2, // using tests.IncCounter as a value is unsupported: it is a function, and a function is
		"corpus/tests/zrealm_curcall_indirect_local.gno":                       1, // cannot cur-call p: a crossing function of an unknown realm called with the caller's cur
		"corpus/tests/zrealm_curcall_static_eval_call_external.gno":            1, // unsupported call target *gnolang.CallExpr
		"corpus/tests/zrealm_curcall_static_eval_defer_external.gno":           2, // defer staticeval.GetTouch() is unsupported: it is a function value, which may call
		"corpus/tests/zrealm_curcall_static_eval_defer_iface_external.gno":     2, // defer pg1.Hit is unsupported: another package may implement it and call recover, and
		"corpus/tests/zrealm_curcall_static_eval_defer_method_external.gno":    1, // cannot cur-call staticeval.GetObj().Hit: a crossing function of
		"corpus/tests/zrealm_curcall_static_eval_iface_external.gno":           1, // cannot cur-call staticeval.GetHitter().Hit: a crossing function of an unknown realm
		"corpus/tests/zrealm_curcall_static_eval_index_external.gno":           1, // unsupported call target *gnolang.IndexExpr
		"corpus/tests/zrealm_curcall_static_eval_local.gno":                    5, // defer GetTarget() is unsupported: it is a function value, which may call recover, and
		"corpus/tests/zrealm_curcall_static_eval_method_external.gno":          1, // cannot cur-call staticeval.GetObj().Hit: a crossing function of
		"corpus/tests/zrealm_curcall_static_eval_ownvar_method_external.gno":   1, // cannot cur-call o.Hit: a crossing function of gno.land/r/tests/vm/staticeval called
		"corpus/tests/zrealm_curcall_static_eval_pkgvar_method_external.gno":   1, // cannot cur-call staticeval.O.Hit: a crossing function of gno.land/r/tests/vm/staticeval
		"corpus/tests/zrealm_curcall_static_eval_side_effect.gno":              1, // unsupported call target *gnolang.IndexExpr
		"corpus/tests/zrealm_launder_o_multidecl_blank.gno":                    1, // a typed var declaration of a call's several results
		"corpus/tests/zrealm_launder_o_multidecl_typepun.gno":                  1, // a typed var declaration of a call's several results
		"corpus/tests/zrealm_launder_p_ptrconv_fill.gno":                       3, // converting a *[]byte to *launderattack.Bytes is unsupported: a write through it also
		"corpus/tests/zrealm_launder_p_ptrwrite_range.gno":                     8, // converting a *launderattack.Bytes to *[]byte is unsupported: a write through it also
		"corpus/tests/zrealm_launder_p_ptrwrite_typepun.gno":                   15, // the conversion to (*launderattack.Bytes) at zrealm_launder_p_ptrconv_fill.gno:19 may
		"corpus/tests/zrealm_launder_p_range_closure.gno":                      2, // a []byte taken from several values at once and put where a
		"corpus/tests/zrealm_launder_rdata_arrdefault.gno":                     4, // recover() is unsupported in try: a recovered panic returns through a path the model cuts
		"corpus/tests/zrealm_launder_rdata_arrdefault_nested.gno":              2, // recover() is unsupported in try: a recovered panic returns through a path the model cuts
		"corpus/tests/zrealm_launder_rdata_arrdefault_nested_owner.gno":        1, // taking the address of a field (&x.f) is unsupported: it has no location of its own in
		"corpus/tests/zrealm_launder_rdata_conv_external_alias_ptr.gno":        2, // constructing a value of gno.land/p/translated/launderrh_conv_external_alias_ptr.P, a
		"corpus/tests/zrealm_launder_rdata_conv_external_multiassign.gno":      1, // constructing a value of gno.land/r/tests/vm/launderrvictim.Immutable, a type of another
		"corpus/tests/zrealm_launder_rdata_conv_external_multidecl.gno":        3, // constructing a value of gno.land/r/tests/vm/launderrvictim.Immutable, a type of another
		"corpus/tests/zrealm_launder_rdata_conv_external_named_ptr_valid.gno":  4, // constructing a value of *gno.land/r/tests/vm/launderrvictim.Immutable, a type of
		"corpus/tests/zrealm_launder_rdata_conv_external_named_struct_ptr.gno": 2, // constructing a value of *gno.land/r/tests/vm/launderrvictim.Immutable, a type of
		"corpus/tests/zrealm_launder_rdata_conv_external_ptr.gno":              2, // constructing a value of *gno.land/r/tests/vm/launderrvictim.Immutable, a type of
		"corpus/tests/zrealm_launder_rdata_conv_external_return.gno":           2, // a struct{Field string} taken from several values at once and put where a
		"corpus/tests/zrealm_launder_rdata_conv_nested.gno":                    14, // a []string taken from several values at once and put where a L goes is unsupported: the
		"corpus/tests/zrealm_launder_rdata_conv_recover.gno":                   19, // Convert may run the conversion to (*Tamper) at
		"corpus/tests/zrealm_previous_kept_shapes.gno":                         15, // storing the realm value kept in the closure capture: realm values are ephemeral
		"corpus/tests/zrealm_previous_user_override.gno":                       3, // storing the realm value kept in the closure capture: realm values are ephemeral
		"corpus/tests/zrealm_seal_constconv_iface.gno":                         3, // an opaque call may write through r: 26: unsupported: a contract-less call may write
		"corpus/tests/zrealm_crossrealm22.gno":               12, // a contract-less call may write through its runtime_Realm argument; two function values with no static target
		"testdata/opq/tp_loop.gno":                           2,
		"testdata/opq/tp_range.gno":                          1,
		"testdata/opq/tp_deep.gno":                           14, // non-pure method calls in ensures + RegisterExtension function value
	}
	for _, gno := range gnoFiles(t) {
		res := cachedTranslate("", gno)
		if res.err != nil {
			t.Fatalf("%s: %v", gno, res.err)
		}
		if got, want := len(res.refusals), expected[filepath.ToSlash(gno)]; got != want {
			t.Errorf("%s: %d refusals, expected %d:\n  %s",
				gno, got, want, strings.Join(res.refusals, "\n  "))
		}
	}
}

// corpusPackageRoots are the whole-package sources now under corpus that a
// single-file translation cannot resolve (their sibling files hold the types
// they use). They are proved by package directory, not file at a time.
var corpusPackageRoots = map[string]bool{
	"corpus/gno.land/r/gnoland/blog/blog.gno":     true,
	"corpus/gno.land/r/gnoland/blog/gnoblog.gno":  true,
	"corpus/gno.land/r/gnoland/blog/util.gno":     true,
	"corpus/gno.land/r/gnoland/wugnot/wugnot.gno": true,
	"corpus/gno.land/r/gov/dao/dao.gno":           true,
	"corpus/gno.land/r/gov/dao/types.gno":         true,
}

// allCorpusExcerpts lists every single-file excerpt source under corpus: every
// .gno that is not a whole-package root, and none from a whole/ directory,
// which is proved as a package and carries no single-file golden.
func allCorpusExcerpts() []string {
	var out []string
	filepath.Walk("corpus", func(p string, info os.FileInfo, err error) error {
		slash := filepath.ToSlash(p)
		if err == nil && !info.IsDir() && strings.HasSuffix(p, ".gno") &&
			!corpusPackageRoots[slash] && !strings.Contains(slash, "/whole/") {
			out = append(out, p)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// corpusExcerpts returns the ~480 upstream corpus excerpts only when the
// `corpus` build tag or GNOPROVE_CORPUS=1 is active, keeping default `go test`
// fast while CI (`go test -tags corpus`) exercises the full corpus.
func corpusExcerpts() []string {
	if !wantCorpus() {
		return nil
	}
	return allCorpusExcerpts()
}

func gnoFiles(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, dir := range []string{"testdata", "examples"} {
		found, err := filepath.Glob(filepath.Join(dir, "*.gno"))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, found...)
	}
	// testdata/opq holds a fixture per opaque-call witness, at several depths;
	// its .vpr are goldens too, or a change there would not be seen (T254).
	// Skip testdata/opq/p (a symlink to ../p) so copied trees that dereference
	// symlinks never pull intentionally broken fixtures (badarity, badtypes,
	// pureassume) into golden or probe walks.
	if err := filepath.Walk("testdata/opq", func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		slash := filepath.ToSlash(p)
		if slash == "testdata/opq/p" {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !info.IsDir() && strings.HasSuffix(p, ".gno") {
			out = append(out, p)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	out = append(out, corpusExcerpts()...)
	sort.Strings(out)
	if len(out) == 0 {
		t.Fatal("no testdata")
	}
	return out
}

func short(path string) string {
	return strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(path), "testdata/"), ".gno")
}

// firstDiff reports the first line that differs, with a little context. A
// whole-file diff of 300 lines of Viper says less than the one line that
// moved.
func firstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(w) || i < len(g); i++ {
		lw, lg := "", ""
		if i < len(w) {
			lw = w[i]
		}
		if i < len(g) {
			lg = g[i]
		}
		if lw != lg {
			return "line " + itoa(i+1) + "\n  want: " + lw + "\n  got:  " + lg
		}
	}
	return "(no line differs, but the files do)"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// goldenOf compares got with the file at path, or rewrites it under -update.
func goldenOf(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden file; run go test -update: %v", err)
	}
	if string(want) != got {
		t.Errorf("output changed:\n%s", firstDiff(string(want), got))
	}
}

// A raw Viper comment ending in `{` must not count as a block opener: the
// method after it still has to be probed for its `requires false`.
func TestVacProbeSkipsComment(t *testing.T) {
	const src = "testdata/vacrawcomment/raw.gno"
	vpr, _, err := translatePackage([]string{src}, false)
	if err != nil {
		t.Fatal(err)
	}
	goldenOf(t, strings.TrimSuffix(src, ".gno")+".vpr", vpr)
	if !strings.Contains(vpr, "// a raw Viper comment that ends with a brace {") {
		t.Fatalf("the fixture lost its raw comment: %s", src)
	}
	probeText, probes := vacuityProbe(vpr, nil)
	names := map[string]bool{}
	for _, p := range probes {
		names[p.name] = true
	}
	if !names["T_Unsat"] {
		t.Errorf("no probe for T_Unsat, so the vacuity run cannot see `requires false`: %v", names)
	}
	if !strings.Contains(probeText, "requires false") {
		t.Errorf("the probe dropped the requires false clause")
	}
}

// A struct whose only field is named v is refused only where its heap
// fields are declared; used by value it translates and proves as before.
func TestValueOnlyFieldV(t *testing.T) {
	paths := []string{"testdata/fieldvvalue/use.gno"}
	vpr, tr, err := translatePackage(paths, false)
	if err != nil {
		t.Fatal(err)
	}
	if r := tr.refusals(); len(r) > 0 {
		t.Fatalf("refused a value-only struct: %v", r)
	}
	goldenOf(t, "testdata/fieldvvalue/use.vpr", vpr)
	for _, want := range []string{"adt Box_v", "Box_v_v: Int", "ensures res0 == b.Box_v_v"} {
		if !strings.Contains(vpr, want) {
			t.Errorf("missing %q in the translation", want)
		}
	}
}
