#!/bin/sh
# Every relative link in README.md and docs/*.md resolves: the file exists
# and, for a #fragment, the target has a heading with that GitHub slug.
# Fenced code is skipped (Viper's old[l](e) looks like a link).
cd "$(dirname "$0")/.."; fail=0
slugs() { grep -E '^#+ ' "$1" | sed -E 's/^#+ //' | tr 'A-Z' 'a-z' | sed -E 's/[^a-z0-9 _-]//g; s/ /-/g'; }
for f in README.md docs/*.md; do
	for l in $(awk '/^```/{f=!f;next} !f { gsub(/`[^`]*`/, ""); print }' "$f" | grep -oE '\]\([^)]+\)' | sed -E 's/^\]\((.*)\)$/\1/' | grep -vE '^[a-z]+:'); do
		p=${l%%#*}; a=; case "$l" in *'#'*) a=${l#*#} ;; esac
		t=$(dirname "$f")/$p; [ -n "$p" ] || t=$f
		[ -e "$t" ] || { echo "$f: $l: no such file"; fail=1; continue; }
		[ -z "$a" ] || slugs "$t" | grep -xF -- "$a" > /dev/null || { echo "$f: $l: no such heading"; fail=1; }
	done
done
[ "$fail" = 0 ] && echo "links resolve." || exit 1
