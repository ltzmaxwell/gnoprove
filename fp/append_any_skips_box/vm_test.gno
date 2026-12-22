package paths2

import "testing"

func TestAppendEqIsFalse(t *testing.T) {
	if AppendEq() {
		t.Fatal("AppendEq returned true, want false: *T and P differ in an interface")
	}
}
