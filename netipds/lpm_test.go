package main_test

import (
	"net/netip"
	"testing"

	"local/iprbench/common"

	"github.com/aromatt/netipds"
)

// netipds looks up prefixes, the probes are converted to /32 and /128
// before the measurement. Contains is PrefixMap.Encompasses, Lookup is
// PrefixMap.ParentOf, both on the immutable PrefixMap.

func newTable(routes []netip.Prefix) *netipds.PrefixMap[uint32] {
	var pmb netipds.PrefixMapBuilder[uint32]
	for i, route := range routes {
		if err := pmb.Set(route, uint32(i)); err != nil {
			panic(err)
		}
	}
	return pmb.PrefixMap()
}

func runContains(b *testing.B, rt *netipds.PrefixMap[uint32], routes []netip.Prefix, modes []common.Mode) {
	for _, pk := range common.ProbeKinds {
		for _, m := range modes {
			b.Run(pk.Name+"/mode="+m.Name, func(b *testing.B) {
				pfxs := common.AddrsToPfxs(pk.Fn(m.Probes, routes))
				mask := m.Probes - 1

				ok := false
				for i := 0; b.Loop(); i++ {
					ok = rt.Encompasses(pfxs[i&mask])
				}
				common.Sink = ok
			})
		}
	}
}

func runLookup(b *testing.B, rt *netipds.PrefixMap[uint32], routes []netip.Prefix, modes []common.Mode) {
	for _, pk := range common.ProbeKinds {
		for _, m := range modes {
			if m.Chase && pk.Miss {
				continue // a miss has no value to depend on, see common.Mode
			}
			b.Run(pk.Name+"/mode="+m.Name, func(b *testing.B) {
				pfxs := common.AddrsToPfxs(pk.Fn(m.Probes, routes))
				mask := m.Probes - 1

				var val uint32
				ok := false
				if m.Chase {
					k := 0
					for b.Loop() {
						_, val, ok = rt.ParentOf(pfxs[k])
						k = (k + 1 + int(val>>31)) & mask
					}
				} else {
					for i := 0; b.Loop(); i++ {
						_, val, ok = rt.ParentOf(pfxs[i&mask])
					}
				}
				common.Sink = [2]any{val, ok}
			})
		}
	}
}

func BenchmarkContainsTier1Pfxs(b *testing.B) {
	runContains(b, newTable(tier1Routes), tier1Routes, common.ModesTier1Contains)
}

func BenchmarkLookupTier1Pfxs(b *testing.B) {
	runLookup(b, newTable(tier1Routes), tier1Routes, common.ModesTier1Lookup)
}

func BenchmarkContainsRandomPfxs(b *testing.B) {
	for _, k := range []int{1_000, 10_000, 100_000} {
		b.Run(common.IntMap[k], func(b *testing.B) {
			runContains(b, newTable(randomRoutes[:k]), randomRoutes[:k], common.ModesRandom)
		})
	}
}

func BenchmarkLookupRandomPfxs(b *testing.B) {
	for _, k := range []int{1_000, 10_000, 100_000} {
		b.Run(common.IntMap[k], func(b *testing.B) {
			runLookup(b, newTable(randomRoutes[:k]), randomRoutes[:k], common.ModesRandom)
		})
	}
}
