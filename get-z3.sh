#!/bin/sh
# Fetches a Linux Z3 5.3.3 for the prover container (`-z3 <dir>/bin`): the
# image's 4.16 crashes on some proofs, and a host (macOS) Z3 cannot run there.
# The default dir is under $HOME, which Docker Desktop shares; override with GNOPROVE_Z3.
set -e
V=5.3.3
DIR=${GNOPROVE_Z3:-$HOME/.gnoprove/z3}
if [ ! -x "$DIR/bin/z3" ]; then
	ZIP=z3-$V-x64-glibc-2.39
	TMP=$(mktemp -d)
	trap 'rm -rf "$TMP"' EXIT
	curl -fsSL -o "$TMP/z3.zip" "https://github.com/Z3Prover/z3/releases/download/z3-$V/$ZIP.zip"
	unzip -q "$TMP/z3.zip" -d "$TMP"
	mkdir -p "$DIR"
	rm -rf "$DIR/bin" "$DIR/include"
	cp -R "$TMP/$ZIP/." "$DIR/"
	test -x "$DIR/bin/z3"
fi
# The label a certificate records: the host cannot run this binary to ask it.
echo "$V" > "$DIR/VERSION"
case "$DIR" in "$HOME"/*) DIR="~${DIR#"$HOME"}" ;; esac
echo "get-z3: z3 $V at $DIR/bin"
