package tests_foo

// @ requires fs != nil && reads(fs.FieldA, 1/4)
// @ ensures  reads(fs.FieldA, 1/4) && len(result) == len(fs.FieldA) + 14
func (fs *FooStringer) String() string

// @ ensures true
func AddFooStringer(_ int, rlm realm, fa string)
