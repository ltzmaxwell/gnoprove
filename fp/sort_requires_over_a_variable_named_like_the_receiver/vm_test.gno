package sortrequiresoveravariablenamedlikethereceiver

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != -5 {
		t.Errorf("got %v, want -5", got)
	}
}
