package main_test

import (
	"net/netip"
	"testing"

	"local/iprbench/common"
)

// kentik/patricia has no lookup without value, so there is no Contains
// benchmark.

func newTable(routes []netip.Prefix) *Table[uint32] {
	rt := NewTable[uint32]()
	for i, route := range routes {
		rt.Insert(route, uint32(i))
	}
	return rt
}

func runLookup(b *testing.B, rt *Table[uint32], routes []netip.Prefix, modes []common.Mode) {
	for _, pk := range common.ProbeKinds {
		for _, m := range modes {
			if m.Chase && pk.Miss {
				continue // a miss has no value to depend on, see common.Mode
			}
			b.Run(pk.Name+"/mode="+m.Name, func(b *testing.B) {
				ips := pk.Fn(m.Probes, routes)
				mask := m.Probes - 1

				var val uint32
				ok := false
				if m.Chase {
					k := 0
					for b.Loop() {
						val, ok = rt.Lookup(ips[k])
						k = (k + 1 + int(val>>31)) & mask
					}
				} else {
					for i := 0; b.Loop(); i++ {
						val, ok = rt.Lookup(ips[i&mask])
					}
				}
				common.Sink = [2]any{val, ok}
			})
		}
	}
}

func BenchmarkLookupTier1Pfxs(b *testing.B) {
	runLookup(b, newTable(tier1Routes), tier1Routes, common.ModesTier1Lookup)
}

func BenchmarkLookupRandomPfxs(b *testing.B) {
	for _, k := range []int{1_000, 10_000, 100_000} {
		b.Run(common.IntMap[k], func(b *testing.B) {
			runLookup(b, newTable(randomRoutes[:k]), randomRoutes[:k], common.ModesRandom)
		})
	}
}
