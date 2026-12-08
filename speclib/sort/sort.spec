// Contracts for standard-library sort.Sort.
// Every clause is restated in oracle/sort and run on the real GnoVM.

assume func sort.Sort(data sort.Interface)
  requires data != nil
  ensures  true
