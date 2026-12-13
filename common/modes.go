package common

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
}

var (
	ModeWarm  = Mode{"warm", 1 << 10, false}
	ModeCold  = Mode{"cold", 1 << 20, false}
	ModeChase = Mode{"chase", 1 << 20, true}
)

// The modes on the full table, for Contains and for Lookup. On the random
// sets of up to 100k prefixes, which fit into the caches largely anyway,
// only warm.
var (
	ModesTier1Contains = []Mode{ModeWarm, ModeCold}
	ModesTier1Lookup   = []Mode{ModeWarm, ModeCold, ModeChase}
	ModesRandom        = []Mode{ModeWarm}
)
