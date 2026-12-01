package anon

import "testing"

// Verbatim bodies of testdata/anonidentity.gno's Tagged and Embedded, whose
// `ensures result` must fail: on the VM both assertions succeed.
func Tagged() bool {
	var v any = struct {
		A int `json:"a"`
	}{1}
	_, ok := v.(struct{ A int })
	return !ok
}

type E struct{ X int }

func Embedded() bool {
	var v any = struct{ E }{E{1}}
	_, ok := v.(struct{ E E })
	return !ok
}

// A tag does not change an unnamed struct's identity.
func TestTagIsNotIdentity(t *testing.T) {
	if Tagged() {
		t.Errorf("Tagged() = true: the VM told a tagged struct from an untagged one")
	}
}

// An embedded field is a field named by its type.
func TestEmbeddedIsNamedField(t *testing.T) {
	if Embedded() {
		t.Errorf("Embedded() = true: the VM told struct{ E } from struct{ E E }")
	}
}
