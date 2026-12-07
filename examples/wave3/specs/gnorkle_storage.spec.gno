package simple

// @ ensures result != nil && acc(result.maxValues)
// @ ensures result.maxValues >= 1
// @ ensures maxValues == 0 ==> result.maxValues == 1
// @ ensures maxValues > 0 ==> result.maxValues == maxValues
func NewStorage(maxValues uint) *Storage

// @ requires s != nil ==> (ownsAll(s.values) && acc(s.maxValues) && s.maxValues >= 1 && len(s.values) <= s.maxValues)
// @ ensures  s != nil ==> (ownsAll(s.values) && acc(s.maxValues) && s.maxValues == old(s.maxValues) && len(s.values) <= s.maxValues)
// @ ensures  s != nil ==> result == nil
func (s *Storage) Put(value string) error

// @ requires readsAll(s.values, 1/2)
// @ ensures  readsAll(s.values, 1/2)
func (s Storage) GetLatest() feed.Value

// @ ensures result == s.values
func (s Storage) GetHistory() []feed.Value
