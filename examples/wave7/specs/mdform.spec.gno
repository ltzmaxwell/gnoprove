// Sidecar specification for gno.land/p/jeronimoalbi/mdform/v0 (unmodified upstream).
//
// Proves Tier 1 structural & builder invariants for Gno-Flavored Markdown forms:
//   - formatAttribute produces name="<escaped>" with length >= len(name)+len(value)+3
//   - assertEvenAttributes guarantees even attribute count on normal return
//   - assertIsValidAttribute guarantees non-empty allowed attribute list on normal return
//   - New constructs a non-nil Form with len(attrs) == len(attributes)/2 and 0 fields
//   - Input, Radio, Checkbox, Textarea, Select, appendInputType return receiver f
//     and strictly append one field (len(f.fields) == old(len(f.fields)) + 1)
//   - String formats a <gno-form>...</gno-form> envelope of length >= 23
package mdform

// @ use "std/html"
// @ use "std/strings"

// @ requires readsAll(attributes, 1/2) && len(attributes) < 1000000000
// @ requires readsAll(formAttributes, 1/4)
// @ ensures  readsAll(attributes, 1/2)
// @ ensures  readsAll(formAttributes, 1/4)
// @ ensures  result != nil
// @ ensures  ownsAll(result.attrs) && ownsAll(result.fields)
// @ ensures  len(result.attrs) == len(attributes) / 2
// @ ensures  len(result.fields) == 0
func New(attributes ...string) *Form {
	// @ invariant readsAll(attributes, 1/2) && len(attributes) < 1000000000
	// @ invariant readsAll(formAttributes, 1/4)
	// @ invariant ownsAll(form.attrs) && ownsAll(form.fields)
	// @ invariant 0 <= i && i <= len(attributes) && i%2 == 0 && len(attributes)%2 == 0
	// @ invariant len(form.attrs) == i / 2 && len(form.fields) == 0
	for {}
}

// @ requires f != nil && ownsAll(f.fields)
// @ requires readsAll(attributes, 1/2) && len(attributes) < 1000000000
// @ requires readsAll(inputAttributes, 1/4)
// @ ensures  ownsAll(f.fields)
// @ ensures  readsAll(attributes, 1/2)
// @ ensures  readsAll(inputAttributes, 1/4)
// @ ensures  result == f
// @ ensures  len(f.fields) == old(len(f.fields)) + 1
func (f *Form) Input(name string, attributes ...string) *Form {
	// @ invariant readsAll(attributes, 1/2) && len(attributes) < 1000000000
	// @ invariant readsAll(inputAttributes, 1/4)
	// @ invariant ownsAll(attrs)
	// @ invariant 0 <= i && i <= len(attributes) && i%2 == 0 && len(attributes)%2 == 0
	for {}
}

// @ requires f != nil && ownsAll(f.fields)
// @ requires readsAll(attributes, 1/2) && len(attributes) < 1000000000
// @ requires readsAll(inputAttributes, 1/4)
// @ ensures  ownsAll(f.fields)
// @ ensures  readsAll(attributes, 1/2)
// @ ensures  readsAll(inputAttributes, 1/4)
// @ ensures  result == f
// @ ensures  len(f.fields) == old(len(f.fields)) + 1
func (f *Form) Radio(name, value string, attributes ...string) *Form

// @ requires f != nil && ownsAll(f.fields)
// @ requires readsAll(attributes, 1/2) && len(attributes) < 1000000000
// @ requires readsAll(inputAttributes, 1/4)
// @ ensures  ownsAll(f.fields)
// @ ensures  readsAll(attributes, 1/2)
// @ ensures  readsAll(inputAttributes, 1/4)
// @ ensures  result == f
// @ ensures  len(f.fields) == old(len(f.fields)) + 1
func (f *Form) Checkbox(name, value string, attributes ...string) *Form

// @ requires f != nil && ownsAll(f.fields)
// @ requires readsAll(attributes, 1/2) && len(attributes) < 1000000000
// @ requires readsAll(textareaAttributes, 1/4)
// @ ensures  ownsAll(f.fields)
// @ ensures  readsAll(attributes, 1/2)
// @ ensures  readsAll(textareaAttributes, 1/4)
// @ ensures  result == f
// @ ensures  len(f.fields) == old(len(f.fields)) + 1
func (f *Form) Textarea(name string, attributes ...string) *Form {
	// @ invariant readsAll(attributes, 1/2) && len(attributes) < 1000000000
	// @ invariant readsAll(textareaAttributes, 1/4)
	// @ invariant ownsAll(attrs)
	// @ invariant 0 <= i && i <= len(attributes) && i%2 == 0 && len(attributes)%2 == 0
	for {}
}

// @ requires f != nil && ownsAll(f.fields)
// @ requires readsAll(attributes, 1/2) && len(attributes) < 1000000000
// @ requires readsAll(selectAttributes, 1/4)
// @ ensures  ownsAll(f.fields)
// @ ensures  readsAll(attributes, 1/2)
// @ ensures  readsAll(selectAttributes, 1/4)
// @ ensures  result == f
// @ ensures  len(f.fields) == old(len(f.fields)) + 1
func (f *Form) Select(name, value string, attributes ...string) *Form {
	// @ invariant readsAll(attributes, 1/2) && len(attributes) < 1000000000
	// @ invariant readsAll(selectAttributes, 1/4)
	// @ invariant ownsAll(attrs)
	// @ invariant 0 <= i && i <= len(attributes) && i%2 == 0 && len(attributes)%2 == 0
	for {}
}

// @ requires readsAll(f.fields, 1/4) && readsAll(f.attrs, 1/4)
// @ ensures  readsAll(f.fields, 1/4) && readsAll(f.attrs, 1/4)
// @ ensures  len(result) >= 23
func (f Form) String() string

// @ requires f != nil && ownsAll(f.fields)
// @ requires readsAll(attributes, 1/2) && len(attributes) < 1000000000
// @ requires readsAll(inputAttributes, 1/4)
// @ ensures  ownsAll(f.fields)
// @ ensures  readsAll(attributes, 1/2)
// @ ensures  readsAll(inputAttributes, 1/4)
// @ ensures  result == f
// @ ensures  len(f.fields) == old(len(f.fields)) + 1
func (f *Form) appendInputType(typeName, name, value string, attributes ...string) *Form {
	// @ invariant readsAll(attributes, 1/2) && len(attributes) < 1000000000
	// @ invariant readsAll(inputAttributes, 1/4)
	// @ invariant ownsAll(attrs)
	// @ invariant 0 <= i && i <= len(attributes) && i%2 == 0 && len(attributes)%2 == 0
	for {}
}

// @ ensures len(result) >= len(name) + len(value) + 3
func formatAttribute(name, value string) string

// @ requires readsAll(attrs, 1/4)
// @ ensures  readsAll(attrs, 1/4)
// @ ensures  len(attrs) % 2 == 0
func assertEvenAttributes(attrs []string)

// @ requires readsAll(attrs, 1/8)
// @ ensures  readsAll(attrs, 1/8)
// @ ensures  len(attrs) >= 1
func assertIsValidAttribute(attr string, attrs []string)
