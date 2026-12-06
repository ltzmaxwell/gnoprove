package home

// @ use "std/realm"
// @ use "chain/runtime"
// @ use "ownable/assert"

// @ requires Admin != nil && acc(Owned(Admin), 1/2)
// @ ensures  acc(Owned(Admin), 1/2)
// @ ensures  callerOf(cur) == ownerOf(Admin) && override == content
func AdminSetOverride(cur realm, content string)

// @ requires Admin != nil && acc(Owned(Admin))
// @ ensures  acc(Owned(Admin))
// @ ensures  callerOf(cur) == old(ownerOf(Admin)) && ownerOf(Admin) == newOwner && newOwner.IsValid()
func AdminTransferOwnership(cur realm, newOwner address)

// @ ensures len(result) > 0
func quoteOfTheBlock() string
