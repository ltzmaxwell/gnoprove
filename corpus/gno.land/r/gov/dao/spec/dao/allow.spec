// The proxy's allowlist as its own proof reads it (the testdata excerpt
// declares the same in a ghost block): InAllowedDAOs' answer, over the list.

// pkg is one of allowedDAOs' entries.
pure func entry(pkg string) bool
  raw requires acc(globals().glob_allowedDAOs, wildcard)
  requires ownsAll(allowedDAOs) && len(allowedDAOs) <= cap(allowedDAOs)
{ exists k int :: {view(allowedDAOs)[k]} 0 <= k && k < len(allowedDAOs) && view(allowedDAOs)[k] == pkg }

// InAllowedDAOs' answer: allowedDAOs is empty, or pkg is one of its entries.
pure func listed(pkg string) bool
  raw requires acc(globals().glob_allowedDAOs, wildcard)
  requires ownsAll(allowedDAOs) && len(allowedDAOs) <= cap(allowedDAOs)
{ len(allowedDAOs) == 0 || entry(pkg) }
