package main_test

import (
	"testing"

	"local/iprbench/common"

	"github.com/gaissmai/bart"
)

// BenchmarkFreeze makes the immutable copy of the full table, the part of
// the build of Frozen and LiteFrozen that comes after the inserts.
func BenchmarkFreeze(b *testing.B) {
	routes := tier1Routes()

	b.Run("impl=Table/data=tier1", func(b *testing.B) {
		rt := tier1Table()
		for b.Loop() {
			common.Sink = rt.Freeze()
		}
		perRoute(b, len(routes))
	})

	b.Run("impl=Lite/data=tier1", func(b *testing.B) {
		lt := new(bart.Lite)
		for _, route := range routes {
			lt.Insert(route)
		}
		for b.Loop() {
			common.Sink = lt.Freeze()
		}
		perRoute(b, len(routes))
	})
}

// perRoute reports the time per route instead of per run.
func perRoute(b *testing.B, routes int) {
	b.ReportMetric(float64(b.Elapsed())/float64(b.N)/float64(routes), "ns/route")
	b.ReportMetric(0, "ns/op")
}
