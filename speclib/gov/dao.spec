// r/gov/dao's allowedDAOs as a client realm sees it (memberstore, treasury):
// InAllowedDAOs admits every caller while the list is empty, the bootstrap
// state, and otherwise exactly its entries. The list changes (UpdateImpl), so
// both words are about the moment it was asked, and "no" says nothing: a later
// call may answer yes. oracle/govdao runs the clause on the VM.

// The list was empty when InAllowedDAOs answered: everyone is admitted.
pure func allowedDAOsEmpty() bool

// pkg was one of the list's entries when InAllowedDAOs answered.
pure func allowedDAO(pkg string) bool

// Everything below is ASSUMED, not checked.
assume func dao.InAllowedDAOs(pkg string) bool
  ensures result ==> (allowedDAOsEmpty() || allowedDAO(pkg))
