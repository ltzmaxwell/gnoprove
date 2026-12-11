// Sibling & stdlib contracts for gno.land/r/aib/ibc/core/emit.gno.
// assertProxyRealm is defined in upgrade.gno:152-156.

assume func assertProxyRealm(a0 int, rlm realm)
  requires true
  ensures  rlm.PkgPath() == corePkgPath

assume func hex.EncodeToString(src []byte) string

assume func (p types.Packet) ProtoMarshal() []byte

assume func (a types.Acknowledgement) ProtoMarshal() []byte
