#!/bin/sh
# Installs a native host Silicon JAR + native host Z3 into ~/.gnoprove/ so
# `gnoprove -local` can verify Gno code on the host JVM with zero Docker daemon.
#
# Requires: Java 17+ (`java`), plus either Docker once (to extract the pinned
# gobra.jar) or an existing JAR passed via SILICON_JAR=/path/to/silicon.jar.
set -e

Z3_VER=5.3.3
PINNED_IMAGE="ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4"
SILICON_DIR=${GNOPROVE_SILICON_DIR:-$HOME/.gnoprove/silicon}
HOST_Z3_DIR=${GNOPROVE_HOST_Z3_DIR:-$HOME/.gnoprove/z3-host}

mkdir -p "$SILICON_DIR" "$HOST_Z3_DIR"

# 1. Native host Z3
if [ ! -x "$HOST_Z3_DIR/bin/z3" ]; then
	OS=$(uname -s)
	ARCH=$(uname -m)
	case "${OS}/${ARCH}" in
		Darwin/arm64)  ZIP="z3-${Z3_VER}-arm64-osx-13.3" SUM=6957e6c75266d7ca8fa77030e86e83d78624567dcdf34cc11f4192fdc6f93c6b ;;
		Darwin/x86_64) ZIP="z3-${Z3_VER}-x64-osx-13.3" SUM=ace69787d5a21762154b103abe68178188f38e02362fb0f82d346621af90f8e7 ;;
		Linux/x86_64)  ZIP="z3-${Z3_VER}-x64-glibc-2.39" SUM=d56f60b06f432f33de5810f7f1a384a339131f361e2d54d08ea83eea14326880 ;;
		Linux/aarch64) ZIP="z3-${Z3_VER}-arm64-glibc-2.38" SUM=d4586e12af2609499e07d615ac578256125b19f396f0d6ca358fe7b22988bcec ;;
		*) echo "get-solver: unsupported host platform ${OS}/${ARCH}; install z3 manually and set GNOPROVE_HOST_Z3" >&2; exit 1 ;;
	esac
	TMP=$(mktemp -d)
	trap 'rm -rf "$TMP"' EXIT
	echo "get-solver: downloading native Z3 ${Z3_VER} (${ZIP})..."
	curl -fsSL -o "$TMP/z3.zip" "https://github.com/Z3Prover/z3/releases/download/z3-${Z3_VER}/${ZIP}.zip"
	GOT=$({ shasum -a 256 "$TMP/z3.zip" 2>/dev/null || sha256sum "$TMP/z3.zip"; } | cut -d' ' -f1)
	[ "$GOT" = "$SUM" ] || { echo "get-solver: ${ZIP}.zip has sha256 ${GOT}, want ${SUM}" >&2; exit 1; }
	unzip -q "$TMP/z3.zip" -d "$TMP"
	rm -rf "$HOST_Z3_DIR/bin" "$HOST_Z3_DIR/include"
	cp -R "$TMP/$ZIP/." "$HOST_Z3_DIR/"
	chmod +x "$HOST_Z3_DIR/bin/z3"
fi
echo "$Z3_VER" > "$HOST_Z3_DIR/VERSION"
echo "get-solver: host z3 ${Z3_VER} ready at ${HOST_Z3_DIR}/bin/z3"

# 2. Silicon / Gobra JAR
if [ ! -f "$SILICON_DIR/gobra.jar" ] && [ ! -f "$SILICON_DIR/silicon.jar" ]; then
	if [ -n "$SILICON_JAR" ] && [ -f "$SILICON_JAR" ]; then
		cp "$SILICON_JAR" "$SILICON_DIR/silicon.jar"
	elif command -v docker >/dev/null 2>&1; then
		echo "get-solver: extracting pinned gobra.jar once from Docker image..."
		CID=$(docker create "$PINNED_IMAGE")
		docker cp "${CID}:/gobra/gobra.jar" "$SILICON_DIR/gobra.jar"
		docker rm "$CID" >/dev/null
	else
		echo "get-solver: no SILICON_JAR given and docker not available to extract gobra.jar" >&2
		exit 1
	fi
fi
echo "get-solver: Silicon JAR ready in ${SILICON_DIR}"
echo "get-solver: run \`gnoprove -doctor\` or \`gnoprove -local -audit file.gno\`"
