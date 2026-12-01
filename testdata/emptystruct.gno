package emptystruct

// An empty struct used by value before its declaration: one ADT for it.

var Order littleEndian

type littleEndian struct{}

func (littleEndian) Name() string { return "LittleEndian" }

func Width() int { return 8 }
