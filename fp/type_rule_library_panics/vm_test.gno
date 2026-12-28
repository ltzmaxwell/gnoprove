package trlp139

import "testing"

func TestTypeRuleLibraryPanics(t *testing.T) {
	defer func() {
		if got := Look(recover().(*T)); got != 5 {
			t.Fatal("got", got, "want", 5)
		}
	}()
	Mk()
	t.Fatal("no panic")
}
