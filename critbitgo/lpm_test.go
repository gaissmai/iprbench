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

func runContains(b *testing.B, rt *Table, routes []netip.Prefix) {
	for _, pk := range common.ProbeKinds {
		b.Run(pk.Name, func(b *testing.B) {
			ips := common.AddrsToIPs(pk.Fn(common.N, routes))

			ok := false
			for i := 0; b.Loop(); i++ {
				ok = rt.Contains(ips[i&common.Mask])
			}
			common.Sink = ok
		})
	}
}

func runLookup(b *testing.B, rt *Table, routes []netip.Prefix) {
	for _, pk := range common.ProbeKinds {
		b.Run(pk.Name, func(b *testing.B) {
			ips := common.AddrsToIPs(pk.Fn(common.N, routes))

			var val any
			ok := false
			for i := 0; b.Loop(); i++ {
				val, ok = rt.Lookup(ips[i&common.Mask])
			}
			common.Sink = [2]any{val, ok}
		})
	}
}

func BenchmarkContainsTier1Pfxs(b *testing.B) {
	runContains(b, newTable(tier1Routes), tier1Routes)
}

func BenchmarkLookupTier1Pfxs(b *testing.B) {
	runLookup(b, newTable(tier1Routes), tier1Routes)
}

func BenchmarkContainsRandomPfxs(b *testing.B) {
	for _, k := range []int{1_000, 10_000, 100_000} {
		b.Run(common.IntMap[k], func(b *testing.B) {
			runContains(b, newTable(randomRoutes[:k]), randomRoutes[:k])
		})
	}
}

func BenchmarkLookupRandomPfxs(b *testing.B) {
	for _, k := range []int{1_000, 10_000, 100_000} {
		b.Run(common.IntMap[k], func(b *testing.B) {
			runLookup(b, newTable(randomRoutes[:k]), randomRoutes[:k])
		})
	}
}
