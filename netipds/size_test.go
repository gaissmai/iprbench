package main_test

import (
	"net/netip"
	"runtime"
	"testing"

	"local/iprbench/common"

	"github.com/aromatt/netipds"
)

// The builder is dropped inside newTable, only the immutable PrefixMap is
// measured.
func runSize(b *testing.B, routes []netip.Prefix) {
	for _, k := range common.SizeRoutes {
		b.Run(common.IntMap[k], func(b *testing.B) {
			var rt *netipds.PrefixMap[uint32]
			bytes := common.HeapDelta(func() { rt = newTable(routes[:k]) })
			runtime.KeepAlive(rt)

			b.ReportMetric(bytes/float64(k), "bytes/route")
			b.ReportMetric(0, "ns/op")
		})
	}
}

func BenchmarkTier1PfxSize(b *testing.B)   { runSize(b, tier1Routes) }
func BenchmarkRandomPfx4Size(b *testing.B) { runSize(b, randomRoutes4) }
func BenchmarkRandomPfx6Size(b *testing.B) { runSize(b, randomRoutes6) }
func BenchmarkRandomPfxSize(b *testing.B)  { runSize(b, randomRoutes) }
