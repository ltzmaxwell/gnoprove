// r/gov/dao's allowedDAOs as a client realm sees it (memberstore, treasury):
// InAllowedDAOs admits every caller while the list is empty, the bootstrap
// state, and otherwise exactly its entries. The proxy's own proof is
// testdata/real/dao/proxy.gno; oracle/govdao runs the clause on the VM.

// The list is empty: the genesis bootstrap, when every caller is admitted.
pure func allowedDAOsEmpty() bool

// pkg is one of the list's entries.
pure func allowedDAO(pkg string) bool

// Everything below is ASSUMED, not checked.
assume func dao.InAllowedDAOs(pkg string) bool
  ensures result == (allowedDAOsEmpty() || allowedDAO(pkg))
