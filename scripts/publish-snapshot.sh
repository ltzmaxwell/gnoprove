#!/bin/sh
# Builds the public snapshot as a 3-way merge (base: the commit gnoprove/main was cut
# from; ours: gnoprove/main; theirs: HEAD minus private notes), failing on any conflict.
# Points branch `publish` at it; never pushes, leaves the worktree and index alone.
set -eu

ours=$(git rev-parse --verify 'gnoprove/main^{commit}')
head=$(git rev-parse --verify 'HEAD^{commit}')
short=$(git rev-parse --short "$head")

# The first snapshot was squashed by hand from d3f7f8794 (the HEAD ancestor whose tree
# differs least from it); later ones name their source in the subject.
first=d3f7f8794
base=$(git log -1 --format=%s "$ours" | sed -n 's/^gnoprove: research snapshot (\([0-9a-f]*\))$/\1/p')
base=$(git rev-parse --verify "${base:-$first}^{commit}")

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
GIT_INDEX_FILE=$tmp/index
export GIT_INDEX_FILE

# theirs: HEAD without the private notes (task reports, the publishing how-to).
git read-tree "$head"
git ls-files | grep -E '^(T[0-9][^/]*\.md|PLAN-evm-lessons\.md|SKELETON\.md|docs/release\.md)$' |
	git update-index --force-remove --stdin
theirs=$(git write-tree)

# On main these certificates only lost -z3, which HEAD also dropped while its args
# moved on; HEAD's side is the merge of both, so the base takes main's text for them.
mergebase=$(git rev-parse "$base^{tree}")
if [ "$base" = "$(git rev-parse "$first^{commit}")" ]; then
	git read-tree "$base"
	for f in corpus/gno.land/r/gnoland/blog/blog.cert.json corpus/gno.land/r/gnoland/wugnot/wugnot.cert.json \
		corpus/gno.land/r/gov/dao/dao.cert.json; do
		git ls-tree "$ours" -- "$f" | git update-index --index-info
	done
	mergebase=$(git write-tree)
fi

if ! out=$(git merge-tree --write-tree --merge-base="$mergebase" "$ours" "$theirs"); then
	printf '%s\n' "$out" | sed '1d; s/^/publish-snapshot: /' >&2
	echo "publish-snapshot: conflict with gnoprove/main; port the user's edit into HEAD" >&2
	exit 1
fi
merged=$(printf '%s\n' "$out" | head -1)

# A published file the merge lacks is carried over unchanged: the snapshot only adds or updates.
git read-tree "$merged"
git ls-files > "$tmp/have"
git ls-tree -r "$ours" | awk -F '\t' 'NR == FNR { have[$0] = 1; next } !($2 in have)' "$tmp/have" - |
	git update-index --add --index-info
tree=$(git write-tree)

# leaks TREE names each private note, and each file whose content, name or link target
# holds this machine's identity (case-insensitive; the module owner's name is allowed),
# a local path, a release label or an advisory, binary files included. Links must be relative.
tok='(^|[^z])m[a]xwell|(^|[^t])zm[a]xwell|(^|[^l])tzm[a]xwell|w[o]rkbench|claude[-]501|/[p]rivate/|[.]claude/'
other='0[.]1[.]0-beta|/[U]sers([^[:alnum:]_]|$)|/[h]ome/|/[v]ar/folders/|notes/[p]e/|GHSA[-]|security/[a]dvisories'
leaks() {
	git ls-tree -r -z --name-only "$1" | tr '\0' '\n' | grep -E '(^|/)(\.pe-[^/]*|T[0-9][^/]*\.md|[^/]*REPORT[^/]*\.md)$' |
		sed 's/$/: private note/'
	git ls-tree -r -z --name-only "$1" | tr '\0' '\n' | grep -iE "$tok" | sed 's/$/: identity in file name/'
	{ git grep -zla -iE "$tok" "$1" -- . || :; git grep -zla -E "$other" "$1" -- . || :; } | tr '\0' '\n' |
		sed "s/^$1://; s/\$/: identity, local path, release label or advisory/" | sort -u
	git ls-tree -r "$1" | awk -F '\t' '$1 ~ /^120000 / { split($1, m, " "); print m[3], $2 }' |
		while read -r sha name; do
			t=$(git cat-file blob "$sha")
			case $t in /*) echo "$name: absolute link" ;; esac
			if printf '%s\n' "$t" | grep -qiE "$tok"; then echo "$name: identity in link target"; fi
			if printf '%s\n' "$t" | grep -qE "$other"; then echo "$name: local path in link target"; fi
		done
}

# Self-test: each planted leak on top of the clean tree must be refused.
# plant [-l] NAME FORMAT ARGS... (-l: a link); tokens are split so this file holds none.
plant() {
	mode=100644
	[ "$1" = -l ] && { mode=120000; shift; }
	n=$1 f=$2
	shift 2
	b=$(printf "$f" "$@" | git hash-object -w --stdin)
	GIT_INDEX_FILE=$tmp/plant git read-tree "$tree"
	GIT_INDEX_FILE=$tmp/plant git update-index --add --cacheinfo "$mode,$b,$n"
	[ -n "$(leaks "$(GIT_INDEX_FILE=$tmp/plant git write-tree)")" ] ||
		{ echo "publish-snapshot: self-test: guard missed $n ($f $*)" >&2; exit 1; }
}
w=work m=max
plant p1.txt '/%s/folders/xy/T/gnoprove-1\n' var
plant p2.txt '~/%sbench/gno/gno\n' $w
plant p2b.txt 'see notes/%s/gnoprove/ledger.md\n' pe
plant p3.txt '$HOME/%sbench/gno/gno\n' $w
plant p4.txt '${HOME}/%sbench\n' $w
plant p5.txt '/%s/tmp/x\n' private
plant p6.txt '/%s/x\n' Users
plant p7.txt '/%s/x\n' home
plant p8.txt 'gnoprove 0.1.%s-beta\n' 0
plant p9.txt 'GHSA%s64hv\n' -
plant p10.txt 'gno/security/%s/x\n' advisories
plant p11.bin 'a\000b /%s/x\n' Users
plant .pe-report.md 'x%s\n' ''
plant docs/.pe-progress 'x%s\n' ''
plant docs/T100-REPORT.md 'x%s\n' ''
plant docs/T5.md 'x%s\n' ''
plant sub/NOTES-REPORT.md 'x%s\n' ''
plant q1.txt 'cd ~/.gnoprove/../%sbench/gno/gno\n' $w
plant q2.txt 'GNO=$HOME/.gnoprove-old/../%sbench/gno\n' $w
plant q3.txt 'cp x ~/r/%sbench-secrets/key\n' $w
plant q3.gno '// cp x ~/r/%sbench-secrets/key\n' $w
plant q4.txt 'cd ~%swell/x\n' $m
plant q5.txt '/tmp/claude-%s/scratchpad/x\n' 501
plant q6.txt 'HOME=/%s\n' Users
plant q7.txt 'file:///%s\n' Users
plant -l r1 '/%s/%swell/x' Users $m
plant -l r2 '../../%sBENCH/x' WORK
plant r3.txt '/users/%swell/x\n' $m
plant r4.sh 'cd "$HOME"/%sbench\n' $w
plant r5.sh 'cd ~"/%sbench"\n' $w
plant r6.sh 'cd ${HOME:-/x}/%sbench\n' $w
plant r7.txt '%%2FUsers%%2F%swell\n' $m
plant 'a:b:~/.gnoprove/x.txt' '/%s/%swell\n' Users $m
plant "docs/${m}Well.txt" 'x%s\n' ''
plant r8.txt 'see ~/.%s/settings.json\n' claude/
plant r9.txt '%sWELL\n' MAX
plant -l r10 '/opt/%s' x
plant r11.txt 'xtz%swell\n' $m
plant r12.txt 'qz%swell\n' $m

bad=$(leaks "$tree")
if [ -n "$bad" ]; then
	printf '%s\n' "$bad" | sed 's/^/publish-snapshot: refused: /' >&2
	exit 1
fi

commit=$(git commit-tree "$tree" -p "$ours" -m "gnoprove: research snapshot ($short)")
git update-ref -m "publish-snapshot: $short" refs/heads/publish "$commit"
echo "publish: $commit on gnoprove/main $(git rev-parse --short "$ours")"
