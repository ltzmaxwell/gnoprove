// chain.SplitPkgSubPath — splits a package or synthesized sub-realm path at ":".
// Every clause is restated in oracle/chain_subpath and run on the real GnoVM.

assume func chain.SplitPkgSubPath(p string) (string, string, bool)
  ensures result2 ==> p == result0 + ":" + result1
  ensures !result2 ==> result0 == p && result1 == ""
