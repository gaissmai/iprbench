// Package main_test measures what only bart has, on the full table:
// persistent updates, transactions, Freeze, and lookups through an
// atomic pointer while a writer publishes new versions (RCU). It is
// written by hand, not generated: there is nothing to compare with.
package main_test

import (
	"net/netip"
	"sync"

	"local/iprbench/common"

	"github.com/gaissmai/bart"
)

const pfxFile = "../testdata/prefixes.txt.gz"

var tier1Routes = sync.OnceValue(func() []netip.Prefix { return common.ReadFullTableShuffled(pfxFile) })

func newTable(routes []netip.Prefix) *bart.Table[uint32] {
	rt := new(bart.Table[uint32])
	for i, route := range routes {
		rt.Insert(route, uint32(i))
	}
	return rt
}

// tier1Table is the full table, built once and shared: the benchmarks
// only derive new versions from it, persistent updates leave it as it is.
var tier1Table = sync.OnceValue(func() *bart.Table[uint32] { return newTable(tier1Routes()) })

// poolSize is the number of prefixes the updates cycle through, a power of
// two.
const poolSize = 1 << 16

// newPrefixes returns poolSize random prefixes of the IP version that are
// not in the full table, to insert.
func newPrefixes(is6 bool) []netip.Prefix {
	rt := tier1Table()
	var cand []netip.Prefix
	if is6 {
		cand = common.RandomRealWorldPrefixes6(4 * poolSize)
	} else {
		cand = common.RandomRealWorldPrefixes4(4 * poolSize)
	}
	pool := make([]netip.Prefix, 0, poolSize)
	for _, pfx := range cand {
		if _, ok := rt.Get(pfx); !ok {
			pool = append(pool, pfx)
		}
		if len(pool) == poolSize {
			return pool
		}
	}
	panic("not enough new prefixes")
}

// oldPrefixes returns poolSize prefixes of the IP version that are in the
// full table, to delete.
func oldPrefixes(is6 bool) []netip.Prefix {
	pool := make([]netip.Prefix, 0, poolSize)
	for _, pfx := range tier1Routes() {
		if pfx.Addr().Is6() == is6 {
			pool = append(pool, pfx)
		}
		if len(pool) == poolSize {
			return pool
		}
	}
	panic("not enough prefixes")
}

// versions are the IP versions of the update benchmarks.
var versions = []struct {
	name string
	is6  bool
}{{"IP4", false}, {"IP6", true}}
