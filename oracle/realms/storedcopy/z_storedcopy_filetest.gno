// PKGPATH: gno.land/r/gnoprove/realms/storedcopy/run
package run

import v "gno.land/r/gnoprove/realms/storedcopybox"

func main(cur realm) {
	println("Assign", v.Assign(cross(cur)))
	println("Var", v.Var(cross(cur)))
	println("Arg", v.Arg(cross(cur)))
	println("Recv", v.Recv(cross(cur)))
	println("Late", v.Late(cross(cur)))
	println("Result", v.Result(cross(cur)))
	println("Lit", v.Lit(cross(cur)))
	println("Conv", v.Conv(cross(cur)))
	println("Any", v.Any(cross(cur)))
	println("Append", v.Append(cross(cur)))
	println("Method", v.Method(cross(cur)))
	println("Captured", v.Captured(cross(cur)))
	println("Inner", v.Inner(cross(cur)))
	println("Range", v.Range(cross(cur)))
	println("RangeArray", v.RangeArray(cross(cur)))
	println("Map", v.Map(cross(cur)))
	println("Box", v.Box(cross(cur)))
	println("Pointer", v.Pointer(cross(cur)))
}

// Output:
// Assign 0
// Var 0
// Arg 0
// Recv 0
// Late 0
// Result 0
// Lit 0
// Conv 0
// Any 0
// Append 0
// Method 0
// Captured 0
// Inner 0
// Range 0
// RangeArray 0
// Map 0
// Box 0
// Pointer 0
