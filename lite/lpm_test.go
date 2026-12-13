package main_test

import (
	"net/netip"
	"testing"

	"local/iprbench/common"

	"github.com/gaissmai/bart"
)

// Lite has no values, so there is no Lookup benchmark.

func newTable(routes []netip.Prefix) *bart.Lite {
	rt := new(bart.Lite)
	for _, route := range routes {
		rt.Insert(route)
	}
	return rt
}

func runContains(b *testing.B, rt *bart.Lite, routes []netip.Prefix, modes []common.Mode) {
	for _, pk := range common.ProbeKinds {
		for _, m := range modes {
			b.Run(pk.Name+"/mode="+m.Name, func(b *testing.B) {
				ips := pk.Fn(m.Probes, routes)
				mask := m.Probes - 1

				ok := false
				for i := 0; b.Loop(); i++ {
					ok = rt.Contains(ips[i&mask])
				}
				common.Sink = ok
			})
		}
	}
}

func BenchmarkContainsTier1Pfxs(b *testing.B) {
	runContains(b, newTable(tier1Routes), tier1Routes, common.ModesTier1Contains)
}

func BenchmarkContainsRandomPfxs(b *testing.B) {
	for _, k := range []int{1_000, 10_000, 100_000} {
		b.Run(common.IntMap[k], func(b *testing.B) {
			runContains(b, newTable(randomRoutes[:k]), randomRoutes[:k], common.ModesRandom)
		})
	}
}
