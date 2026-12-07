package regexporacle

import (
	"regexp"
	"testing"
)

func TestRegexpContracts(t *testing.T) {
	// assume func regexp.Compile(expr string) (*regexp.Regexp, error)
	//   ensures result1 == nil ==> result0 != nil
	if re, err := regexp.Compile("^abc$"); err == nil && re == nil {
		t.Fatal("Compile returned nil without error")
	}
	// assume func regexp.MustCompile(str string) *regexp.Regexp
	//   ensures result != nil
	if re := regexp.MustCompile("^abc$"); re == nil {
		t.Fatal("MustCompile returned nil")
	}
	re := regexp.MustCompile("^abc$")
	// assume pure func (re *regexp.Regexp) MatchString(s string) bool
	//   requires re != nil
	//   ensures  true
	if !re.MatchString("abc") || re.MatchString("xyz") {
		t.Fatal("MatchString mismatch")
	}
	// assume pure func (re *regexp.Regexp) String() string
	//   requires re != nil
	//   ensures  len(result) >= 0
	if len(re.String()) < 0 {
		t.Fatal("String negative")
	}
}
