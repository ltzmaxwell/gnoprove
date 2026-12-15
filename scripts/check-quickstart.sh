#!/bin/sh
# Runs every `$ ` line of docs/guide.md's "Try it" block in one scratch session
# (cd carries over) and fails unless its output holds the line printed under
# it. The gno clone is a symlink to the local checkout instead. Then it
# installs this tree into a temp GOBIN and checks that binary (install).
# GNOPROVE_OFFLINE=1 skips the walk and the docker pull: both need network.
set -e
cd "$(dirname "$0")/.."
GNO=$(cd "${GNO:-${GNOROOT:-../gno}}" && pwd)
TMP=$(mktemp -d)
# The Linux Z3 get-z3.sh fetched, if any, added to each -verify/-cert;
# looked up per command, since `sh get-z3.sh` is one of them.
z3bin() { Z3BIN=${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin; [ -x "$Z3BIN/z3" ] || Z3BIN=; }
trap 'rm -rf "$TMP"' EXIT
awk '/^## Try it/{on=1;next} on&&/^## /{exit} on' docs/guide.md |
	awk '/^```/{n++;next} n==1' > "$TMP/block"
grep -c '^\$ ' "$TMP/block" > /dev/null || { echo "quickstart: no commands"; exit 1; }
here=$(pwd)
mkdir "$TMP/s"
if [ -n "$GNOPROVE_OFFLINE" ]; then
	echo "quickstart: GNOPROVE_OFFLINE set, README walk not run (it clones)"
else
echo "$TMP/s" > "$TMP/cwd"
while IFS= read -r line; do
	case "$line" in
	'$ '*) cmd=${line#\$ }; continue ;;
	esac
	printf '$ %s\n' "$cmd"
	if [ "$cmd" = "git clone https://github.com/gnolang/gno" ]; then
		ln -s "$GNO" "$(cat "$TMP/cwd")/gno"
		echo "quickstart: not run, $GNO linked in its place"
		continue
	fi
	case "$cmd" in
	'docker pull '*@sha256:*)
		pull_img=${cmd#'docker pull '}
		if docker image inspect "$pull_img" > /dev/null 2>&1; then
			echo "$pull_img"
			echo "quickstart: pinned digest already present locally"
			continue
		fi
		;;
	esac
	# One Silicon at a time: other runs share the Docker daemon.
	while [ "$(docker ps --format '{{.Image}}' | grep -c gobra || true)" -ne 0 ]; do sleep 30; done
	z3bin
	run=$cmd
	case "$cmd" in *'./gnoprove -'*) echo "quickstart: z3 ${Z3BIN:-from the gobra image}" >&2 ;; esac
	[ -z "$Z3BIN" ] || run=$(printf '%s\n' "$cmd" |
		sed -E "s#\./gnoprove -(verify|cert) #./gnoprove -z3 '$Z3BIN' -\1 #g")
	out=$(cd "$(cat "$TMP/cwd")" && sh -c "$run; rc=\$?; pwd > '$TMP/cwd'; exit \$rc" < /dev/null 2>&1) ||
		{ echo "$out"; echo "quickstart: FAIL: $cmd"; exit 1; }
	echo "$out"
	printf '%s\n' "$out" | tr -d '\r' | grep -qxF -- "$line" ||
		{ echo "quickstart: FAIL: no line \"$line\" from: $cmd"; exit 1; }
	# Test this revision, not the published one: overlay HEAD on the clone.
	case "$cmd" in *ltzmaxwell/gnoprove*)
		top=$(git rev-parse --show-toplevel) pre=$(git rev-parse --show-prefix)
		git -C "$top" archive "HEAD:$pre" | tar -x -C "$(cat "$TMP/cwd")"
		test -f "$(cat "$TMP/cwd")/scripts/check-quickstart.sh" ;;
	esac
done < "$TMP/block"
echo "quickstart: every command ran as written"
fi

# The install section: this tree's module, installed as a user would get it.
echo '$ go install .'
mkdir "$TMP/bin"
GOBIN="$TMP/bin" go install .
GP="$TMP/bin/gnoprove"
ver=$("$GP" -version)
printf '%s\n' "$ver"
echo "installed gnoprove: $(printf '%s\n' "$ver" | head -1 | sed 's/^gnoprove //')"
want=$(grep -oE 'sha256:[0-9a-f]{64}' main.go | head -1)
printf '%s\n' "$ver" | grep -F -- "$want" > /dev/null ||
	{ echo "quickstart: FAIL: installed -version does not name $want"; exit 1; }
Z3DIR=${GNOPROVE_Z3:-$HOME/.gnoprove/z3}
label="image default"
[ ! -s "$Z3DIR/VERSION" ] || label=$(cat "$Z3DIR/VERSION")
printf '%s\n' "$ver" | grep -xF -- "z3 $label" > /dev/null ||
	{ echo "quickstart: FAIL: installed -version does not say z3 $label"; exit 1; }
img=$(printf '%s\n' "$ver" | sed -n 's/^image //p')
if [ -z "$GNOPROVE_OFFLINE" ]; then
	if docker image inspect "$img" > /dev/null 2>&1; then
		echo "quickstart: $img already present locally"
	else
		echo "\$ docker pull $img"
		docker pull -q "$img"
	fi
fi
first=$(ls examples/*.gno | head -1)
while [ "$(docker ps --format '{{.Image}}' | grep -c gobra || true)" -ne 0 ]; do sleep 30; done
z3bin
echo "\$ gnoprove ${Z3BIN:+-z3 $Z3BIN }-verify -vacuity $first"
out=$("$GP" ${Z3BIN:+-z3 "$Z3BIN"} -verify -vacuity -o "$TMP/first.vpr" "$first" 2>&1) ||
	{ echo "$out"; echo "quickstart: FAIL: installed gnoprove -verify -vacuity $first"; exit 1; }
echo "$out"
printf '%s\n' "$out" | grep -E -- '^verified [1-9][0-9]* functions' > /dev/null ||
	{ echo "quickstart: FAIL: no \"verified N functions\" from the installed binary"; exit 1; }
echo "quickstart: the installed binary verified $first"
