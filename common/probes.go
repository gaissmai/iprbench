package common

import (
	"fmt"
	"math/rand/v2"
	"net/netip"
	"slices"
	"sync"

	"github.com/gaissmai/extnetip"
)

// The probe addresses for the lookup benchmarks. They are generated
// independently of the implementations under test: a matching address is
// drawn uniformly from inside a random route, a missing address uniformly
// from the address space and checked against coverage, a sorted list of
// address ranges built from the routes. The result depends only on the
// arguments, see the seeds in prefixes.go.

// ProbeKind is a kind of probe addresses for the lookup benchmarks. Name
// is part of the benchmark names, in the key=value form of benchstat.
type ProbeKind struct {
	Name string
	Fn   func(n int, routes []netip.Prefix) []netip.Addr
	Miss bool
}

// ProbeKinds are the four kinds of probes every lookup benchmark runs.
var ProbeKinds = []ProbeKind{
	{"ip=4/probe=match", MatchManyIP4, false},
	{"ip=6/probe=match", MatchManyIP6, false},
	{"ip=4/probe=miss", MissManyIP4, true},
	{"ip=6/probe=miss", MissManyIP6, true},
}

// InternalProbeKinds are the probes inside of InternalPrefixes.
var InternalProbeKinds = []ProbeKind{
	{"ip=4/probe=internal", MatchManyIP4, false},
	{"ip=6/probe=internal", MatchManyIP6, false},
}

// LongestMatch returns the index of the longest route containing ip, a
// linear scan: the reference for the correctness tests.
func LongestMatch(routes []netip.Prefix, ip netip.Addr) (idx int, ok bool) {
	idx, best := -1, -1
	for i, pfx := range routes {
		if pfx.Bits() > best && pfx.Contains(ip) {
			idx, best = i, pfx.Bits()
		}
	}
	return idx, idx >= 0
}

// MatchManyIP4 returns n random IPv4 addresses covered by the routes.
func MatchManyIP4(n int, routes []netip.Prefix) []netip.Addr {
	return cachedProbes(probeKey{sliceData(routes), len(routes), n, false, false, false}, func() []netip.Addr {
		return matchMany(n, routes, false)
	})
}

// MatchManyIP6 returns n random IPv6 addresses covered by the routes.
func MatchManyIP6(n int, routes []netip.Prefix) []netip.Addr {
	return cachedProbes(probeKey{sliceData(routes), len(routes), n, true, false, false}, func() []netip.Addr {
		return matchMany(n, routes, true)
	})
}

// MissManyIP4 returns n random IPv4 addresses not covered by the routes.
func MissManyIP4(n int, routes []netip.Prefix) []netip.Addr {
	return cachedProbes(probeKey{sliceData(routes), len(routes), n, false, true, false}, func() []netip.Addr {
		return missMany(n, routes, false)
	})
}

// MissManyIP6 returns n random IPv6 addresses in 2000::/3 not covered by
// the routes. Outside of 2000::/3 a miss is found at the root already.
func MissManyIP6(n int, routes []netip.Prefix) []netip.Addr {
	return cachedProbes(probeKey{sliceData(routes), len(routes), n, true, true, false}, func() []netip.Addr {
		return missMany(n, routes, true)
	})
}

// The probe sets are cached per routes slice and size: the benchmarks ask
// for the same set on every run, the cold and the chase mode share theirs,
// and a set of 1M probes takes a moment to generate. The returned slices
// are shared, callers must not change them, nor the routes.
type probeKey struct {
	routes          *netip.Prefix // first element of the routes slice
	nRoutes, probes int
	is6, miss, zipf bool
}

var probeCache sync.Map

func cachedProbes(key probeKey, gen func() []netip.Addr) []netip.Addr {
	if v, ok := probeCache.Load(key); ok {
		return v.([]netip.Addr)
	}
	v, _ := probeCache.LoadOrStore(key, gen())
	return v.([]netip.Addr)
}

// matchMany picks a random route of the IP version and a random address
// inside it, n times. Such an address is covered by construction.
func matchMany(n int, routes []netip.Prefix, is6 bool) []netip.Addr {
	pfxs := filterVersion(routes, is6)
	if len(pfxs) == 0 {
		panic(fmt.Sprintf("no IPv%d routes to match", ipVersion(is6)))
	}

	prng := newRand(seedFor(is6), uint64(n)<<32|uint64(len(routes)))
	result := make([]netip.Addr, 0, n)
	for range n {
		pfx := pfxs[prng.IntN(len(pfxs))]
		result = append(result, randomAddrIn(prng, pfx))
	}
	return result
}

// missMany draws random addresses of the IP version until n of them are
// not covered by the routes.
func missMany(n int, routes []netip.Prefix, is6 bool) []netip.Addr {
	cov := coverageOf(routes, is6)

	prng := newRand(seedFor(is6)+1, uint64(n)<<32|uint64(len(routes)))
	result := make([]netip.Addr, 0, n)
	for i := 0; len(result) < n; i++ {
		if i > 1_000*n+1_000_000 {
			panic(fmt.Sprintf("found only %d of %d missing IPv%d addresses", len(result), n, ipVersion(is6)))
		}
		if ip := randomAddr(prng, is6); !cov.contains(ip) {
			result = append(result, ip)
		}
	}
	return result
}

// randomAddrIn returns a uniformly random address inside pfx.
func randomAddrIn(prng *rand.Rand, pfx netip.Prefix) netip.Addr {
	b := pfx.Masked().Addr().AsSlice()
	for i := range b {
		netBits := min(max(pfx.Bits()-8*i, 0), 8)
		hostMask := byte(0xff >> netBits)
		b[i] |= byte(prng.Uint32()) & hostMask
	}
	ip, _ := netip.AddrFromSlice(b)
	return ip
}

// coverage is the address space covered by a set of prefixes of one IP
// version, as sorted, disjoint ranges.
type coverage []addrRange

type addrRange struct{ first, last netip.Addr }

// contains reports whether ip is in one of the ranges.
func (c coverage) contains(ip netip.Addr) bool {
	// first range starting after ip, the one before may contain it
	i, _ := slices.BinarySearchFunc(c, ip, func(r addrRange, ip netip.Addr) int {
		if r.first.Compare(ip) <= 0 {
			return -1
		}
		return 1
	})
	return i > 0 && ip.Compare(c[i-1].last) <= 0
}

func newCoverage(pfxs []netip.Prefix) coverage {
	rs := make(coverage, 0, len(pfxs))
	for _, pfx := range pfxs {
		first, last := extnetip.Range(pfx)
		rs = append(rs, addrRange{first, last})
	}
	slices.SortFunc(rs, func(a, b addrRange) int { return a.first.Compare(b.first) })

	// merge overlapping ranges, nested prefixes included
	merged := rs[:0]
	for _, r := range rs {
		if n := len(merged); n > 0 && r.first.Compare(merged[n-1].last) <= 0 {
			if r.last.Compare(merged[n-1].last) > 0 {
				merged[n-1].last = r.last
			}
			continue
		}
		merged = append(merged, r)
	}
	return slices.Clip(merged)
}

// coverageOf returns the coverage of the routes of the IP version, built
// once per routes slice: the benchmarks ask for it again on every run.
func coverageOf(routes []netip.Prefix, is6 bool) coverage {
	key := coverageKey{sliceData(routes), len(routes), is6}
	if c, ok := coverageCache.Load(key); ok {
		return c.(coverage)
	}
	c := newCoverage(filterVersion(routes, is6))
	coverageCache.Store(key, c)
	return c
}

type coverageKey struct {
	data *netip.Prefix
	n    int
	is6  bool
}

var coverageCache sync.Map

func sliceData(s []netip.Prefix) *netip.Prefix {
	if len(s) == 0 {
		return nil
	}
	return &s[0]
}

func filterVersion(routes []netip.Prefix, is6 bool) []netip.Prefix {
	var out []netip.Prefix
	for _, pfx := range routes {
		if pfx.Addr().Is6() == is6 {
			out = append(out, pfx)
		}
	}
	return out
}

func seedFor(is6 bool) uint64 {
	if is6 {
		return seedRandomV6
	}
	return seedRandomV4
}

func ipVersion(is6 bool) int {
	if is6 {
		return 6
	}
	return 4
}
