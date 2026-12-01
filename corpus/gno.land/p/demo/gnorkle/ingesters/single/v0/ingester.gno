// Verbatim from gno.land/p/demo/gnorkle/ingesters/single/v0 (ingester.gno)
// but for the `// @` lines.
package single

import (
	"gno.land/p/demo/gnorkle/gnorkle/v0"
	"gno.land/p/demo/gnorkle/ingester/v0"
)

// ValueIngester is an ingester that ingests a single value.
type ValueIngester struct {
	value string
}

// Type returns the type of the ingester.
// ingester.TypeSingle is the zero value of ingester.Type.
// @ ensures result == 0
func (i *ValueIngester) Type() ingester.Type {
	return ingester.TypeSingle
}

// Ingest ingests a value provided by the given agent address.
// @ requires owns(i.value)
// @ ensures  owns(i.value)
// @ ensures  result == (i != nil) && i != nil ==> i.value == value
// @ ensures  !result ==> result2 != nil
func (i *ValueIngester) Ingest(value, providerAddress string) (bool, error) {
	if i == nil {
		return false, ingester.ErrUndefined
	}

	i.value = value
	return true, nil
}

// CommitValue commits the ingested value to the given storage instance.
// @ requires reads(i.value)
// @ ensures  reads(i.value)
// @ ensures  i == nil ==> result != nil
func (i *ValueIngester) CommitValue(valueStorer gnorkle.Storage, providerAddress string) error {
	if i == nil {
		return ingester.ErrUndefined
	}

	return valueStorer.Put(i.value)
}
