package address

import "testing"

// Empty, not bech32, bad UTF-8 and valid: neither method may panic on any.
var flagSamples = []address{
	"", "not-an-address", address("\xff\xfe\x00"), "g1", "G1JG8MTUTU9KHHFWC4NXMUHCPFTF0PAJDHFVSQF5",
	"g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5",
}

func panics(f func()) (p bool) {
	defer func() {
		if recover() != nil {
			p = true
		}
	}()
	f()
	return
}

// TestFlagsHoldOnTheMachine restates the nopanic flags of address.spec.
func TestFlagsHoldOnTheMachine(t *testing.T) {
	for _, a := range flagSamples {
		// assume pure func (a address) IsValid() bool
		//   nopanic
		if panics(func() { a.IsValid() }) {
			t.Errorf("IsValid() of %q panics", string(a))
		}
		// assume pure func (a address) String() string
		//   nopanic
		if panics(func() { a.String() }) {
			t.Errorf("String() of %q panics", string(a))
		}
	}
}
