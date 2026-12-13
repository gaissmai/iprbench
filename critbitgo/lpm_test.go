package main_test

import (
	"net/netip"
	"testing"

	"local/iprbench/common"
)

// critbitgo takes net.IP and net.IPNet, the probes and routes are
// converted before the measurement.

func newTable(routes []netip.Prefix) *Table {
	rt := NewTable()
	for i, route := range routes {
		rt.Insert(common.PfxToIPNet(route), uint32(i))
	}
	return rt
}

func runContains(b *testing.B, rt *Table, routes []netip.Prefix, modes []common.Mode) {
	for _, pk := range common.ProbeKinds {
		for _, m := range modes {
			b.Run(pk.Name+"/mode="+m.Name, func(b *testing.B) {
				ips := common.AddrsToIPs(pk.Fn(m.Probes, routes))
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

func runLookup(b *testing.B, rt *Table, routes []netip.Prefix, modes []common.Mode) {
	for _, pk := range common.ProbeKinds {
		for _, m := range modes {
			if m.Chase && pk.Miss {
				continue // a miss has no value to depend on, see common.Mode
			}
			b.Run(pk.Name+"/mode="+m.Name, func(b *testing.B) {
				ips := common.AddrsToIPs(pk.Fn(m.Probes, routes))
				mask := m.Probes - 1

				var val any
				ok := false
				if m.Chase {
					k := 0
					for b.Loop() {
						val, ok = rt.Lookup(ips[k])
						k = (k + 1 + int(val.(uint32)>>31)) & mask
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
