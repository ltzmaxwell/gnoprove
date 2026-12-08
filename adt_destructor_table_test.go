package main

import "testing"

// TestAdtDestructorFieldTable pins the table lookup T334 requires: a real
// destructor of H1 is one, and a map-contents field or a user name is not.
func TestAdtDestructorFieldTable(t *testing.T) {
	tr := &translator{fields: map[string][]structField{
		"H1": {{name: "X"}},
	}}
	if !tr.adtDestructor("x.H1_v_X") {
		t.Error("x.H1_v_X should be a destructor")
	}
	for _, s := range []string{"x.map_H2_v_Int", "x.a_v_b", "x.node_v_a"} {
		if tr.adtDestructor(s) {
			t.Errorf("%q should not be a destructor", s)
		}
	}
}
