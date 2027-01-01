#!/bin/sh
# run-check.sh [go test flags]: tests of runcheck/ with a VM that reports each
# function entry and return. Only this build sees the patched VM files.
set -eu
cd "$(dirname "$0")/.."
mod=$(go list -m -f '{{.Dir}}' github.com/gnolang/gno)
o=${RUNCHECK_TMP:-$(mktemp -d)}
[ -n "${RUNCHECK_TMP:-}" ] || trap 'chmod -R u+w "$o"; rm -rf "$o"' EXIT
vm=$o/gno/gnovm/pkg/gnolang
if [ -f "$vm/runhook.go" ] && [ "$(cat "$o/from" 2>/dev/null)" != "$mod" ]; then
	echo "run-check: $o holds the VM of another version; give RUNCHECK_TMP a new folder" >&2
	exit 1
fi
if [ ! -f "$vm/runhook.go" ]; then
	mkdir -p "$o/gno"
	for d in "$mod"/*; do # the tests read examples/ from GNOROOT, not from here
		case $(basename "$d") in examples | docs | misc | contribs | node_modules) ;; *) cp -R "$d" "$o/gno/" ;; esac
	done
	chmod -R u+w "$o/gno"
	awk '{print} /^func \(m \*Machine\) PopFrameAndReturn\(\) \{$/{print "\tif RunHook != nil {\n\t\tRunHook(m, true)\n\t}"; n++}
		END{if (n != 1) exit 1}' "$mod/gnovm/pkg/gnolang/machine.go" >"$vm/machine.go" || { echo "run-check: PopFrameAndReturn moved" >&2; exit 1; }
	awk '{print} /^func \(m \*Machine\) doOpCall\(\) \{$/ || /^\tm\.PushFrameCall\(&dfr\.Source\.Call, fv, recv, true\)$/{print "\tdefer func() {\n\t\tif RunHook != nil {\n\t\t\tRunHook(m, false)\n\t\t}\n\t}()"; n++}
		END{if (n != 2) exit 1}' "$mod/gnovm/pkg/gnolang/op_call.go" >"$vm/op_call.go" || { echo "run-check: doOpCall or its twin for defer moved" >&2; exit 1; }
	printf '%s\n' 'package gnolang' '' '// RunHook is told of each function entry (false) and return (true).' 'var RunHook func(m *Machine, leave bool)' >"$vm/runhook.go"
	echo "$mod" >"$o/from"
fi
cp go.mod "$o/go.mod"; cp go.sum "$o/go.sum"
GOWORK=off go mod edit -replace "github.com/gnolang/gno=$o/gno" "$o/go.mod"
GOWORK=off go test -tags runcheck -modfile "$o/go.mod" "$@" ./runcheck
