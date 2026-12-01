// The avl_iterate oracle: the four walks gnoprove's avl/ledger and
// avl/objects modules assume about p/nt/avl, restated as Gno assertions and
// run on the real VM. The callback facts (held key, value, range, rank) are
// observed by recording what the walk hands the callback.
package avl_iterate
