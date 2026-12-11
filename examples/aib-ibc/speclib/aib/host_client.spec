// Verified client contracts for gno.land/p/aib/ibc/host/v0
// (backed by examples/aib-ibc/p_ibc_host_v0.spec.gno).

use "std/strings"

assume func host.PortIdentifierValidator(id string) error
  ensures result == nil ==> strings.TrimSpace(id) != "" && !strings.Contains(id, "/") && 2 <= len(id) && len(id) <= 128

assume func host.ClientIdentifierValidator(id string) error
  ensures result == nil ==> strings.TrimSpace(id) != "" && !strings.Contains(id, "/") && 4 <= len(id) && len(id) <= 64
