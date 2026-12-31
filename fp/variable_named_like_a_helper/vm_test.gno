package variablenamedlikeahelper

import "testing"

func TestVM(t *testing.T) {
	if got := F("a", "b") == strLt("a", "b"); got != false {
		t.Errorf("F('a', 'b') == strLt('a', 'b') = %v, want false", got)
	}
}
