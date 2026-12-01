// Verbatim from gno.land/r/archive/boards (role.gno) but for `// @`
// lines: the permission names, data only.
package boards

type Permission string

const (
	DeletePermission Permission = "role:delete"
	EditPermission   Permission = "role:edit"
)
