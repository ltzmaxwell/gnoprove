package tests
// Verbatim from gno.land/p/demo/tests/v0: the whole package, but for
// `// @` lines. The mutators write exactly the value they are named for; the
// realm accessors and Exec are as in p/demo/tests/subtests/v0.

import (
	"chain/runtime"
	"chain/runtime/unsafe"

	psubtests "gno.land/p/demo/tests/subtests/v0"
)

const World = "world"

// CurrentRealmPath is the path of the frame's current realm. The realm model
// keeps it, but a /p/ entry has no `cur` term to compare it against.
func CurrentRealmPath() string {
	return unsafe.CurrentRealm().PkgPath()
}

//----------------------------------------
// cross realm test vars

type TestRealmObject2 struct {
	Field string
}

// @ requires owns(o2.Field)

// @ ensures  owns(o2.Field) && o2.Field == "modified"

func (o2 *TestRealmObject2) Modify() {
	o2.Field = "modified"
}

// Value-receiver mutator. By Go/Gno semantics this only mutates the
// method's local copy. Used by readonly-taint filetests to probe
// whether a receiver carrying the sticky N_Readonly bit propagates
// the bit onto the method-frame copy.
// @ ensures o2.Field == "modified-val"

func (o2 TestRealmObject2) ModifyVal() {
	o2.Field = "modified-val"
}

// Unexported mutator. Used by the method-expression visibility filetest:
// `(*tests.TestRealmObject2).clearField` from outside this package must
// be rejected at preprocess time.
// @ requires owns(o2.Field)

// @ ensures  owns(o2.Field) && o2.Field == ""

func (o2 *TestRealmObject2) clearField() {
	o2.Field = ""
}

var (
	somevalue1 TestRealmObject2
	SomeValue2 TestRealmObject2
	SomeValue3 *TestRealmObject2
)

func init() {
	somevalue1 = TestRealmObject2{Field: "init"}
	SomeValue2 = TestRealmObject2{Field: "init"}
	SomeValue3 = &TestRealmObject2{Field: "init"}
}

// @ ensures somevalue1.Field == "modified"

func ModifyTestRealmObject2a() {
	somevalue1.Field = "modified"
}

// @ ensures SomeValue2.Field == "modified"

func ModifyTestRealmObject2b() {
	SomeValue2.Field = "modified"
}

// @ ensures SomeValue3.Field == "modified"

func ModifyTestRealmObject2c() {
	SomeValue3.Field = "modified"
}

// The frame's previous realm; it is opaque to the ghost language.

func GetPreviousRealm() runtime.Realm {
	return unsafe.PreviousRealm()
}

// psubtests is upstream and carries no contract, so this is opaque too.

func GetPSubtestsPreviousRealm() runtime.Realm {
	return psubtests.GetPreviousRealm()
}

// Warning: unsafe pattern.
/*@

contract Run()

contract RunWithRealm(ctx int, rlm realm)

@*/

// @ requires fn is Run

func Exec(fn func()) {
	fn()
}

// ExecRlm mirrors Exec but threads the caller's rlm into the callback
// so the callback can use `cross(rlm)` instead of bare `cross`.
// @ requires fn is RunWithRealm

func ExecRlm(_ int, rlm realm, fn func(_ int, rlm realm)) {
	fn(0, rlm)
}
