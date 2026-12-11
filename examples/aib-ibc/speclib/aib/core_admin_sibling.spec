// Sibling-file contract for assertGovernance defined in gno.land/r/aib/ibc/core/admin.gno.
// Verified independently in examples/aib-ibc/r_core_admin.spec.gno.

assume func assertGovernance(cur realm, action string)
  requires true
  ensures  cur.Previous().PkgPath() == IBCGovPath
