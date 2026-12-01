// PKGPATH: gno.land/r/demo/ownableinit

// The package's Ownable is made by its init, so init owns it and every
// clause below states Owned(glob_Ownable()) as its premise.
// @ use "ownable/owner"
package ownableinit

import "gno.land/p/nt/ownable/v0"

var Ownable *ownable.Ownable

// @ ensures Owned(glob_Ownable())
func init() {
	Ownable = ownable.NewWithAddress("g125em6arxsnj49vx35f0n0z34putv5ty3376fg5")
}

// @ requires Ownable != nil && Owned(glob_Ownable())
// @ ensures  Owned(glob_Ownable()) && result == ownerOf(glob_Ownable())
func Owner() address {
	return Ownable.Owner()
}
