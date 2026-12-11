// Verified client contracts for gno.land/r/aib/ibc/core app registration helpers
// (backed by examples/aib-ibc/r_core_app.spec.gno) and strings.IndexByte.

assume func core.AppPkgPath(portID string) string

assume func core.RegisterApp(cur realm, portID string, a app.IBCApp)

assume pure func strings.IndexByte(s string, c byte) int
