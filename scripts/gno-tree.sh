#!/bin/sh
# gno-tree.sh DIR: put the gno clone DIR at GNO_COMMIT and add the p/nt packages
# that only the nt-libs branch has: the corpus proves them too.
# gno-tree.sh -clean DIR: list the .gno files of DIR that are neither's.
set -eu
clean=
[ "$1" != -clean ] || { clean=1; shift; }
pin=$(tr -d ' \n' < "$(dirname "$0")/../GNO_COMMIT")
extra=7c0d7e340b42a168d7ce96c212f0c4595a712505
pkgs=
for p in accesscontrol checkpoint eip712 fixed merkleproof ownable2step pausable; do
	pkgs="$pkgs examples/gno.land/p/nt/$p"
done
if [ -n "$clean" ]; then
	has=
	git -C "$1" cat-file -e "$extra^{commit}" 2> /dev/null && has=1
	git -C "$1" status --porcelain --untracked-files=all -- examples/gno.land gnovm/stdlibs | sed 's/^...//' | grep '\.gno$' |
		while read -r f; do
			git -C "$1" ls-files --error-unmatch "$f" > /dev/null 2>&1 || { echo "$f"; continue; }
			case " $pkgs " in *" $(echo "$f" | cut -d/ -f1-5) "*)
				[ -z "$has" ] || ! git -C "$1" diff --quiet "$extra" -- "$f" || continue ;;
			esac
			echo "$f"
		done
	exit 0
fi
git -C "$1" checkout -q --detach "$pin"
git -C "$1" cat-file -e "$extra^{commit}" 2> /dev/null || git -C "$1" fetch -q origin "$extra"
# shellcheck disable=SC2086 # a list of paths
git -C "$1" checkout -q "$extra" -- $pkgs
echo "$1: gno $pin, with 7 packages of $extra"
