package tests

// @ ensures true
func CurrentRealmPath() string

// @ requires o2 != nil && owns(o2.Field)
// @ ensures  owns(o2.Field) && o2.Field == "modified"
func (o2 *TestRealmObject2) Modify()

// @ ensures true
func (o2 TestRealmObject2) ModifyVal()

// @ requires o2 != nil && owns(o2.Field)
// @ ensures  owns(o2.Field) && o2.Field == ""
func (o2 *TestRealmObject2) clearField()

// @ requires somevalue1 != nil && owns(somevalue1.Field) && SomeValue2 != nil && owns(SomeValue2.Field)
// @ ensures  somevalue1 != nil && owns(somevalue1.Field) && somevalue1.Field == "init"
// @ ensures  SomeValue2 != nil && owns(SomeValue2.Field) && SomeValue2.Field == "init"
// @ ensures  SomeValue3 != nil && owns(SomeValue3.Field) && SomeValue3.Field == "init"
func init()

// @ requires somevalue1 != nil && owns(somevalue1.Field)
// @ ensures  somevalue1 != nil && owns(somevalue1.Field) && somevalue1.Field == "modified"
func ModifyTestRealmObject2a()

// @ requires SomeValue2 != nil && owns(SomeValue2.Field)
// @ ensures  SomeValue2 != nil && owns(SomeValue2.Field) && SomeValue2.Field == "modified"
func ModifyTestRealmObject2b()

// @ requires SomeValue3 != nil && owns(SomeValue3.Field)
// @ ensures  SomeValue3 != nil && owns(SomeValue3.Field) && SomeValue3.Field == "modified"
func ModifyTestRealmObject2c()

// @ ensures true
func GetPreviousRealm() runtime.Realm

// @ ensures true
func GetPSubtestsPreviousRealm() runtime.Realm

// @ ensures true
func Exec(fn func())

// @ ensures true
func ExecRlm(_ int, rlm realm, fn func(_ int, rlm realm))
