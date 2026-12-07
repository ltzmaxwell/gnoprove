package calls

import (
	"chain"
	"chain/runtime"
	"chain/runtime/unsafe"
	"regexp"
	"strings"
	"testing"
)

func TestClausesHoldOnTheMachine(t *testing.T) {
	var b strings.Builder
	// assume func (b *strings.Builder) Grow(n int)
	if b.Grow(4); b.Len() != 0 {
		t.Error("Grow wrote")
	}
	for _, c := range []byte("ab-1") {
		// assume func (b *strings.Builder) WriteByte(c byte) error
		//   ensures result == nil
		if err := b.WriteByte(c); err != nil {
			t.Errorf("WriteByte(%q) = %v", c, err)
		}
	}
	// assume func (b *strings.Builder) String() string
	if s := b.String(); s != "ab-1" {
		t.Errorf("String() = %q", s)
	}
	re := regexp.MustCompile(`^[a-z]+$`)
	// assume func (re *regexp.Regexp) MatchString(s string) bool
	if !re.MatchString("abc") || re.MatchString("a1") {
		t.Error("MatchString")
	}
	// assume func chain.Emit(typ string, attrs ...string)
	if chain.Emit("E", "k", "v"); false {
		t.Error("unreachable")
	}
	// assume pure func runtime.ChainHeight() int64
	//   ensures result >= 0
	if h := runtime.ChainHeight(); h < 0 || h != runtime.ChainHeight() {
		t.Errorf("ChainHeight() = %d", h)
	}
	// assume pure func unsafe.CurrentRealm() realm
	if r := unsafe.CurrentRealm(); r.Address() != unsafe.CurrentRealm().Address() {
		t.Error("CurrentRealm not pure")
	}
	// assume func (r realm) String() string
	if s := unsafe.CurrentRealm().String(); s == "" {
		t.Error("realm String is empty")
	}
	// assume pure func runtime.ChainID() string
	if id := runtime.ChainID(); id != runtime.ChainID() {
		t.Error("ChainID changed")
	}
}
