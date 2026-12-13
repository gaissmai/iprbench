package main_test

import (
	"testing"

	"local/iprbench/common"

	"github.com/gaissmai/bart"
)

func BenchmarkInsertRandomPfxs(b *testing.B) {
	for _, k := range []int{1_000, 10_000, 100_000, 200_000} {
		randomPfxs := common.RandomRealWorldPrefixes(k)

		b.Run(common.IntMap[k], func(b *testing.B) {
			for b.Loop() {
				rt := new(bart.Table[uint32])
				for i, route := range randomPfxs {
					rt.Insert(route, uint32(i))
				}
			}
			b.ReportMetric(float64(b.Elapsed())/float64(k)/float64(b.N), "ns/route")
			b.ReportMetric(0, "ns/op")
		})
	}
}

func BenchmarkDeleteRandomPfxs(b *testing.B) {
	for _, k := range []int{1_000, 10_000, 100_000, 200_000} {
		randomPfxs := common.RandomRealWorldPrefixes(k)

		b.Run(common.IntMap[k], func(b *testing.B) {
			for b.Loop() {
				b.StopTimer()
				rt := newTable(randomPfxs)
				b.StartTimer()

				for _, route := range randomPfxs {
					rt.Delete(route)
				}
			}
			b.ReportMetric(float64(b.Elapsed())/float64(k)/float64(b.N), "ns/route")
			b.ReportMetric(0, "ns/op")
		})
	}
}
