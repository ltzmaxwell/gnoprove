package valueplain

// ID has the shape a pure function may take, but no pure contract.
type ID string

func (i ID) String() string { return string(i) }
