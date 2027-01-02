package realmwrittenafteritiskept

import "testing"

// PANICS: cannot persist realm value
func TestVM(cur realm, t *testing.T) {
	F(cross(cur))
}
