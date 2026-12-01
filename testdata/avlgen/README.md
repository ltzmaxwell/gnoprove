# avlgen: the testdata/avl*.gno fixtures, rebuilt from the corpus

`gen-avl-fixtures.sh` rebuilds every derived `testdata/avl*.gno` from
`corpus/gno.land/p/nt/avl/v0/avl_read.gno` and one spec here, then regenerates
the `.vpr` with `go test -run 'TestGolden$' -update .`. `check-avlgen.sh`
fails when a committed fixture or golden drifts from that.

A spec is a declaration selection plus one twin edit:

    # avlcontents_has_inner.gno
    package: avlcontents
    decls: Node Tree use Node.Has Node.getLeftNode Node.getRightNode Node.Get

    === edit
    <old literal text>
    === new
    <new literal text>

    === append
    <hand-written witness>

`decls:` names declarations of the corpus in output order; the generator takes
their current text verbatim, so a corpus edit reaches every fixture keeping
that declaration. `=== edit` replaces the literal `old` text once (`=== edit-all`
replaces every occurrence); `=== append` adds a hand-written body after the
selection. Bodies are re-based: a fixture is never a stale copy of the corpus,
only the selection plus the twin edit.

    sh gen-avl-fixtures.sh            # rebuild .gno and .vpr
    sh gen-avl-fixtures.sh --check    # exit 1 on drift
    sh gen-avl-fixtures.sh --gno-only # rebuild .gno, leave .vpr alone

## Base and twin edit

"Base" is the corpus declaration selection. "Edit" is the one change that
makes the fixture a twin; witnesses are appended bodies and are not part of
the proof target they sit next to.

| Fixture | Base | Twin edit |
|---|---|---|
| avlcontents.gno | Node, Tree, use, Has, getLeftNode, getRightNode, Get | none: the read-path excerpt |
| avlcontents_witness.gno | avlcontents | append `witness()` |
| avlcontents_ownerget.gno | avlcontents | append `ownerGet()` |
| avlcontents_absent.gno | Node, Tree, use | append `absent()` |
| avlcontents_wrong_answer.gno | avlcontents | Get: leaf match returns `0, nil, false` |
| avlcontents_wrong_value.gno | avlcontents | Get: leaf match returns `0, nil, true` |
| avlcontents_nil_value.gno | avlcontents | Get: lower-absent branch returns `node.value` |
| avlcontents_descent_get.gno | avlcontents | Get compares `node.key < key` |
| avlcontents_descent_has.gno | avlcontents | Has compares `node.key < key` |
| avlcontents_has_inner.gno | avlcontents | Has returns `node.height == 0` on a match |
| avlcontents_erase_has.gno | avlcontents | Has and Get own the predicate; Has nils the matched value |
| avlcontents_erase_other.gno | avlcontents | Has and Get own the predicate; Get nils both absent values |
| avltree.gno | whole corpus | append `treeWitness()` |
| avltree_drop.gno | whole corpus | Tree.Set stores nil for the new node |
| avltree_false.gno | whole corpus | `// @ assert false` in Tree.Set |
| avltree_get_unsorted.gno | whole corpus | Tree.Get drops `treeSorted` and its asserts |
| avltree_witness_wrong.gno | whole corpus | witness asserts `vb9 == two` |
| avlwrite.gno | helpers, NewNode, Tree | append `rotateCaller()` |
| avlwrite_swap.gno | avlwrite | calcHeightAndSize owns both children and swaps them |
| avlwrite_lose.gno | avlwrite | rotateRight caches a fresh empty node, so the size assert fails |
| avlwrite_newnode.gno | avlwrite | NewNode stores `key + "x"` |
| avlwrite_false.gno | avlwrite | `// @ assert false` in rotateRight |
| avlwrite_balance_drop.gno | avlwrite | balance returns the left child, no rotation |
| avlwrite_disorder.gno | avlwrite | rotateRight gives its new root the key `"zz"`, so the order breaks |
| avlsize_wrap.gno | helpers, NewNode, Tree | calcHeightAndSize drops the size requires |
| avlset.gno | avlwrite's set plus Node.Set | append `setCaller()` |
| avlset_false.gno | avlset | `// @ assert false` in Node.Set |
| avlset_leafkey.gno | avlset | Node.Set's replacement leaf stores `node.key` |
| avlset_equalleft.gno | avlset | Node.Set descends on `<=` |
| avlset_nil.gno | avlset | Node.Set inserts `nil` |
| avlset_min.gno | avlset | Set's `minKey` ensures becomes `== key` |
| avlheight_nosize.gno | avlset | Node.Set drops the size requires |
| avlheight_norecurse.gno | avlset | heightFitsNoRight skips the right child's recursive call |
| avlbal_false.gno | avlwrite | `// @ assert false` after balance's MemS unfold |
| avlbal_norotate.gno | avlwrite | balance skips the left-heavy case, and drops the unchanged-branch gap assert, so the Mem fold fails on the gap |
| avlbal_wrongrot.gno | avlwrite | the left-heavy case calls rotateLeft |
| avlsorted.gno | Node, Tree, use | append `lemmas()` |
| avlsorted_weak.gno | Node, Tree, use | append `ok()` with the `weakSorted` definitions |

## Not derivable

- `testdata/avl.gno` is the hand-written P0.5 skeleton: its own `Node` with
  no `value` field, its own inline `Mem` predicate, and hand-written
  contracts. It is not an excerpt of `avl_read.gno`, so it is not generated.

The witness bodies (`treeWitness`, `witness`, `ownerGet`, `absent`, `lemmas`,
`rotateCaller`, `setCaller`, `ok`) are hand-written text carried as append
hunks in the specs, so the fixture file itself is derived.
