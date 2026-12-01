// The ownable oracle: the clauses gnoprove's ownable/owner module assumes
// about p/nt/ownable, restated as Gno assertions and run on the real VM. The
// ghost ownerOf is a shadow: the address NewWithAddress was given, moved by
// every TransferOwnership that returned nil.
package ownable
