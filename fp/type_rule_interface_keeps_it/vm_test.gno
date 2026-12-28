package triki139

import "testing"

type keep struct{ t *T }

func (k *keep) Take(t *T) { k.t = t }

func TestTypeRuleInterfaceKeepsIt(t *testing.T) {
	k := &keep{}
	Each(k)
	if got := Look(k.t); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
