package common

import (
	"math/rand/v2"
	"net/netip"
)

// Mode is a way to run the lookup benchmarks, after the cache sweep of
// bart: few probes keep the touched nodes in L1/L2, many probes spread
// the lookups over the whole table, and a chain of dependent lookups
// measures the latency instead of the throughput.
//
//	warm:  1Ki probes, independent lookups, the nodes stay in the caches
//	cold:  1Mi probes, independent lookups, the CPU overlaps their cache
//	       misses (throughput)
//	chase: the same 1Mi probes, the index of the next probe depends on
//	       the value found by the lookup, every lookup waits for the
//	       previous one (latency)
//	zipf:  1Mi probes drawn from the 1Mi probes of cold with a Zipf
//	       distribution, s = 1.1: few destinations get most of the
//	       lookups, as in real traffic; the top 100 get about half, the
//	       top 1000 about 70%. Independent lookups (throughput), between
//	       warm and cold: the hot paths stay in the caches, the long tail
//	       doesn't
//
// The chase depends on the value, not on ok: inside a lookup, ok is a
// constant on each path, the CPU predicts the branch and knows ok before
// the loads arrive, the chain would not wait. The values are route
// indexes below 2^31, so val>>31 is 0, which the compiler can't know. So
// chase runs only for Lookup, not for Contains, and only for the matching
// probes: a miss returns the zero value, a constant again.
type Mode struct {
	Name   string
	Probes int // a power of two
	Chase  bool
	Zipf   bool
}

var (
	ModeWarm  = Mode{Name: "warm", Probes: 1 << 10}
	ModeCold  = Mode{Name: "cold", Probes: 1 << 20}
	ModeZipf  = Mode{Name: "zipf", Probes: 1 << 20, Zipf: true}
	ModeChase = Mode{Name: "chase", Probes: 1 << 20, Chase: true}
)

// The modes on the full table, for Contains and for Lookup. On the
// Tier1-like sets of up to 100k prefixes, which fit into the caches
// largely anyway, only warm.
var (
	ModesTier1Contains = []Mode{ModeWarm, ModeCold, ModeZipf}
	ModesTier1Lookup   = []Mode{ModeWarm, ModeCold, ModeZipf, ModeChase}
	ModesTier1Like     = []Mode{ModeWarm}
)

// ProbesFor returns the probes of kind pk for mode m: m.Probes addresses,
// for zipf drawn from the probes of cold.
func ProbesFor(pk ProbeKind, m Mode, routes []netip.Prefix) []netip.Addr {
	if !m.Zipf {
		return pk.Fn(m.Probes, routes)
	}
	base := pk.Fn(m.Probes, routes)
	key := probeKey{routes: sliceData(routes), nRoutes: len(routes), probes: m.Probes, is6: base[0].Is6(), miss: pk.Miss, zipf: true}
	return cachedProbes(key, func() []netip.Addr { return zipfOf(base, m.Probes) })
}

// zipfS is the exponent of the Zipf distribution, rand.NewZipf needs s > 1.
const zipfS = 1.1

// zipfOf draws n probes from base with a Zipf distribution: base[0] is the
// most frequent destination, base[k] has a weight of 1/(k+1)^s. base is
// in random order, so the frequent destinations are random addresses.
func zipfOf(base []netip.Addr, n int) []netip.Addr {
	prng := newRand(seedZipf, uint64(len(base)))
	zipf := rand.NewZipf(prng, zipfS, 1, uint64(len(base)-1))
	out := make([]netip.Addr, n)
	for i := range out {
		out[i] = base[zipf.Uint64()]
	}
	return out
}
