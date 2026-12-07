package nestedpkg

// @ use "std/realm"
// @ use "std/slicesplit"
// @ use "std/strings"

// @ ensures result ==> strings.HasPrefix(rlm.Previous().PkgPath() + "/", rlm.PkgPath() + "/")
func IsCallerSubPath(_ int, rlm realm) bool

// @ ensures strings.HasPrefix(rlm.Previous().PkgPath() + "/", rlm.PkgPath() + "/")
func AssertCallerIsSubPath(_ int, rlm realm)

// @ ensures result ==> strings.HasPrefix(rlm.PkgPath() + "/", rlm.Previous().PkgPath() + "/")
func IsCallerParentPath(_ int, rlm realm) bool

// @ ensures strings.HasPrefix(rlm.PkgPath() + "/", rlm.Previous().PkgPath() + "/")
func AssertCallerIsParentPath(_ int, rlm realm)

// @ ensures true
func IsSameNamespace(_ int, rlm realm) bool

// @ ensures true
func AssertIsSameNamespace(_ int, rlm realm)

// @ ensures len(result) >= 0
func nsFromPath(pkgpath string) string
