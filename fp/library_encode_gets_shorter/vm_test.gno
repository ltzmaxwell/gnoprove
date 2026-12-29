package legs149

import "testing"

func TestLibraryEncodeGetsShorter(t *testing.T) {
	enc, err := Encode("\u212a\u212a\u212a\u212a\u212a", nil)
	if err != nil || len(enc) != 12 {
		t.Fatal("got", len(enc), err, "want 12")
	}
}
