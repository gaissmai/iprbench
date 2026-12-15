package main_test

import (
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"local/iprbench/common"

	"github.com/gaissmai/bart"
)

var rcuHits atomic.Int64

// BenchmarkRCU looks up the full table from GOMAXPROCS goroutines
// through an atomic pointer, loaded for every lookup, as in akvorado,
// nebula or Tailscale. A writer goroutine meanwhile publishes new versions
// made with InsertPersist and DeletePersist:
//
//	writer=off: no writer, the parallel lookups alone
//	writer=10k: up to 10,000 updates per second, in batches every 1ms
//	writer=max: as many updates as the writer manages
//
// The writer shares the CPUs with the readers, run with -cpu=2,4,...;
// updates/s is what it managed. The readers pay for the copied paths that
// replace nodes in their caches, and for the garbage collector.
func BenchmarkRCU(b *testing.B) {
	routes := tier1Routes()
	pool := newPrefixes(false)

	var ptr atomic.Pointer[bart.Table[uint32]]
	for _, pk := range common.ProbeKinds[:2] { // the matching probes
		probes := pk.Fn(common.ModeCold.Probes, routes)
		mask := len(probes) - 1

		for _, w := range []struct {
			name   string
			perSec int // < 0: no writer, 0: no limit
		}{{"off", -1}, {"10k", 10_000}, {"max", 0}} {
			b.Run("data=tier1/"+pk.Name+"/writer="+w.name, func(b *testing.B) {
				ptr.Store(tier1Table())
				var stop func() int
				if w.perSec >= 0 {
					stop = startWriter(&ptr, pool, w.perSec)
				}

				var start atomic.Int64
				b.ResetTimer() // RunParallel doesn't, the setup above isn't measured
				b.RunParallel(func(pb *testing.PB) {
					i := int(start.Add(1)) * 4099 // a prime, each goroutine starts elsewhere
					hits := 0
					for pb.Next() {
						if _, ok := ptr.Load().Lookup(probes[i&mask]); ok {
							hits++
						}
						i++
					}
					rcuHits.Add(int64(hits))
				})

				if stop != nil {
					b.ReportMetric(float64(stop())/b.Elapsed().Seconds(), "updates/s")
				}
			})
		}
	}
}

// startWriter starts a goroutine that publishes new versions of the table
// in ptr: the pool prefixes are inserted, in the next round deleted, and
// so on. perSec limits the updates per second, 0 means no limit; when the
// writer gets the CPU only now and then, it catches up on the updates due
// since its start, the rate holds on average. stop ends the goroutine and
// returns the number of updates.
func startWriter(ptr *atomic.Pointer[bart.Table[uint32]], pool []netip.Prefix, perSec int) (stop func() int) {
	done := make(chan struct{})
	result := make(chan int)

	update := func(n int) {
		pfx := pool[n&(len(pool)-1)]
		t := ptr.Load()
		if (n/len(pool))%2 == 0 {
			t = t.InsertPersist(pfx, 0)
		} else {
			t = t.DeletePersist(pfx)
		}
		ptr.Store(t)
	}

	go func() {
		n := 0
		if perSec == 0 {
			for {
				select {
				case <-done:
					result <- n
					return
				default:
				}
				for range 64 { // look for done every 64 updates
					update(n)
					n++
				}
			}
		}

		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		begin := time.Now()
		for {
			select {
			case <-done:
				result <- n
				return
			case <-ticker.C:
			}
			due := int(time.Since(begin).Seconds() * float64(perSec))
			for ; n < due; n++ {
				update(n)
			}
		}
	}()

	return func() int {
		close(done)
		return <-result
	}
}

// TestWriterWithReaders runs the writer without limit and with a limit
// next to parallel readers on a small table, for the race detector, and
// checks that the readers always see a complete version.
func TestWriterWithReaders(t *testing.T) {
	routes := common.Tier1LikePrefixes4(10_000)
	probe := routes[0].Addr()
	pool := common.Tier1LikePrefixes4(10_000 + poolSize)[10_000:]

	for _, perSec := range []int{0, 10_000} {
		var ptr atomic.Pointer[bart.Table[uint32]]
		first := newTable(routes)
		ptr.Store(first)
		stop := startWriter(&ptr, pool, perSec)

		// The limited writer publishes on a 1ms tick, the readers may be
		// done before: they go on until they see a new version, so that
		// reads and updates overlap, at most until the deadline.
		deadline := time.Now().Add(5 * time.Second)
		waiting := func() bool {
			return perSec > 0 && ptr.Load() == first && time.Now().Before(deadline)
		}

		var bad atomic.Int64
		done := make(chan struct{})
		for range 4 {
			go func() {
				for i := 0; i < 20_000 || waiting(); i++ {
					// routes[0] is never written, every version must have it
					if _, ok := ptr.Load().Lookup(probe); !ok {
						bad.Add(1)
					}
				}
				done <- struct{}{}
			}()
		}
		for range 4 {
			<-done
		}
		time.Sleep(20 * time.Millisecond)
		n := stop()

		if bad.Load() != 0 {
			t.Errorf("perSec %d: %d lookups missed a route that is in every version", perSec, bad.Load())
		}
		if n == 0 {
			t.Errorf("perSec %d: the writer made no update", perSec)
		}
	}
}
