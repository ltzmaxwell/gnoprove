package single

// @ ensures result >= 0
func (i *ValueIngester) Type() ingester.Type

// @ requires i != nil ==> acc(i.value)
// @ ensures  i != nil ==> (acc(i.value) && i.value == value)
// @ ensures  i == nil ==> !result
// @ ensures  i != nil ==> (result && result2 == nil)
func (i *ValueIngester) Ingest(value, providerAddress string) (bool, error)

// @ requires i != nil ==> (acc(i.value, 1/2) && valueStorer != nil)
// @ ensures  i != nil ==> acc(i.value, 1/2)
func (i *ValueIngester) CommitValue(valueStorer gnorkle.Storage, providerAddress string) error
