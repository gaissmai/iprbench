package common

import (
	"math/rand/v2"
	"net/netip"
	"slices"
	"testing"
)

const pfxFile = "../testdata/prefixes.txt.gz"

// coveredBrute is the reference for coverage: a linear scan.
func coveredBrute(routes []netip.Prefix, ip netip.Addr) bool {
	for _, pfx := range routes {
		if pfx.Contains(ip) {
			return true
		}
	}
	return false
}

func TestProbesDeterministic(t *testing.T) {
	t.Parallel()
	routes := RandomRealWorldPrefixes(10_000)

	gens := map[string]func(int, []netip.Prefix) []netip.Addr{
		"MatchIP4": MatchManyIP4,
		"MatchIP6": MatchManyIP6,
		"MissIP4":  MissManyIP4,
		"MissIP6":  MissManyIP6,
	}
	for name, gen := range gens {
		first := gen(1_000, routes)

		// other generators in between must not change the result
		_ = RandomRealWorldPrefixes(100)
		for _, other := range gens {
			_ = other(10, routes)
		}

		if second := gen(1_000, routes); !slices.Equal(first, second) {
			t.Errorf("%s: two calls with the same arguments differ", name)
		}
	}

	if !slices.Equal(RandomRealWorldPrefixes(1_000), RandomRealWorldPrefixes(1_000)) {
		t.Error("RandomRealWorldPrefixes: two calls differ")
	}
}

func TestRandomPrefixes(t *testing.T) {
	t.Parallel()
	p4 := RandomRealWorldPrefixes4(10_000)
	p6 := RandomRealWorldPrefixes6(10_000)

	if !slices.Equal(RandomRealWorldPrefixes4(1_000), p4[:1_000]) {
		t.Error("RandomRealWorldPrefixes4: first k of n differ from k")
	}
	global := netip.MustParsePrefix("2000::/3")
	for _, pfx := range p4 {
		if !pfx.Addr().Is4() || pfx.Bits() < 8 || pfx.Bits() > 28 || pfx != pfx.Masked() {
			t.Fatalf("bad IPv4 prefix %s", pfx)
		}
	}
	for _, pfx := range p6 {
		if !pfx.Addr().Is6() || pfx.Bits() < 16 || pfx.Bits() > 56 || pfx != pfx.Masked() || !global.Contains(pfx.Addr()) {
			t.Fatalf("bad IPv6 prefix %s", pfx)
		}
	}

	all := RandomRealWorldPrefixes(10_000)
	var n6 int
	for _, pfx := range all {
		if pfx.Addr().Is6() {
			n6++
		}
	}
	if len(all) != 10_000 || n6 != 2_000 {
		t.Errorf("RandomRealWorldPrefixes(10_000): %d prefixes, %d IPv6, want 10000, 2000", len(all), n6)
	}
}

func TestProbesAgainstBruteForce(t *testing.T) {
	t.Parallel()
	routes := RandomRealWorldPrefixes(2_000)

	for _, ip := range MatchManyIP4(2_000, routes) {
		if !ip.Is4() || !coveredBrute(routes, ip) {
			t.Fatalf("MatchManyIP4: %s is not a covered IPv4 address", ip)
		}
	}
	for _, ip := range MatchManyIP6(2_000, routes) {
		if !ip.Is6() || !coveredBrute(routes, ip) {
			t.Fatalf("MatchManyIP6: %s is not a covered IPv6 address", ip)
		}
	}
	for _, ip := range MissManyIP4(2_000, routes) {
		if !ip.Is4() || coveredBrute(routes, ip) {
			t.Fatalf("MissManyIP4: %s is not a missing IPv4 address", ip)
		}
	}
	for _, ip := range MissManyIP6(2_000, routes) {
		if !ip.Is6() || coveredBrute(routes, ip) {
			t.Fatalf("MissManyIP6: %s is not a missing IPv6 address", ip)
		}
	}
}

func TestCoverageAgainstBruteForce(t *testing.T) {
	t.Parallel()
	// nested and overlapping prefixes, plus the default routes
	routes := append(RandomRealWorldPrefixes(2_000),
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("10.1.0.0/16"),
		netip.MustParsePrefix("10.1.2.0/24"),
		netip.MustParsePrefix("11.0.0.0/8"),
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("2001:db8:1::/48"),
	)
	prng := rand.New(rand.NewPCG(7, 7))

	for _, is6 := range []bool{false, true} {
		cov := newCoverage(filterVersion(routes, is6))
		for range 20_000 {
			ip := randomAddr(prng, is6)
			if got, want := cov.contains(ip), coveredBrute(routes, ip); got != want {
				t.Fatalf("coverage.contains(%s) = %v, want %v", ip, got, want)
			}
		}
		// the borders of every range
		for _, r := range cov {
			for _, ip := range []netip.Addr{r.first, r.last, r.first.Prev(), r.last.Next()} {
				if !ip.IsValid() {
					continue
				}
				if got, want := cov.contains(ip), coveredBrute(routes, ip); got != want {
					t.Fatalf("coverage.contains(%s) = %v, want %v", ip, got, want)
				}
			}
		}
	}

	for _, pfx := range []string{"0.0.0.0/0", "::/0"} {
		def := []netip.Prefix{netip.MustParsePrefix(pfx)}
		cov := newCoverage(def)
		is6 := def[0].Addr().Is6()
		if !cov.contains(randomAddr(prng, is6)) {
			t.Errorf("%s does not cover a random address", pfx)
		}
	}
}

func TestFullTable(t *testing.T) {
	t.Parallel()
	pfxs := ReadFullTableShuffled(pfxFile)

	seen := make(map[netip.Prefix]bool, len(pfxs))
	var n4, n6 int
	for _, pfx := range pfxs {
		if !pfx.IsValid() || pfx != pfx.Masked() || seen[pfx] {
			t.Fatalf("invalid, unmasked or duplicate prefix %s", pfx)
		}
		seen[pfx] = true
		if pfx.Addr().Is4() {
			n4++
		} else {
			n6++
		}
	}
	// see testdata/README.md
	if n4 != 1_079_475 || n6 != 263_049 {
		t.Errorf("full table: %d IPv4 and %d IPv6 prefixes, want 1079475 and 263049", n4, n6)
	}

	if !slices.Equal(pfxs[:100], ReadFullTableShuffled(pfxFile)[:100]) {
		t.Error("ReadFullTableShuffled: two calls differ")
	}
	if slices.IsSortedFunc(pfxs[:100], func(a, b netip.Prefix) int { return a.Addr().Compare(b.Addr()) }) {
		t.Error("ReadFullTableShuffled: not shuffled")
	}
}

func TestModes(t *testing.T) {
	t.Parallel()
	for _, modes := range [][]Mode{ModesTier1Contains, ModesTier1Lookup, ModesRandom} {
		for _, m := range modes {
			if m.Probes&(m.Probes-1) != 0 {
				t.Errorf("mode %s: %d probes, not a power of two", m.Name, m.Probes)
			}
		}
	}
	for _, m := range ModesTier1Contains {
		if m.Chase {
			t.Errorf("mode %s: chase needs a value, Contains has none", m.Name)
		}
	}
}

func TestZipf(t *testing.T) {
	t.Parallel()
	routes := RandomRealWorldPrefixes(10_000)
	pk := ProbeKinds[0]
	base := pk.Fn(ModeZipf.Probes, routes)
	probes := ProbesFor(pk, ModeZipf, routes)

	if len(probes) != ModeZipf.Probes {
		t.Fatalf("%d zipf probes, want %d", len(probes), ModeZipf.Probes)
	}
	if !slices.Equal(probes, ProbesFor(pk, ModeZipf, routes)) {
		t.Error("two calls differ")
	}

	// every probe is one of the base, and the top 1000 destinations get
	// about 70% of the probes, see Mode
	rank := make(map[netip.Addr]int, len(base))
	for i, ip := range base {
		if _, ok := rank[ip]; !ok {
			rank[ip] = i
		}
	}
	top := 0
	for _, ip := range probes {
		r, ok := rank[ip]
		if !ok {
			t.Fatalf("%s is not one of the base probes", ip)
		}
		if r < 1000 {
			top++
		}
	}
	if share := float64(top) / float64(len(probes)); share < 0.6 || share > 0.8 {
		t.Errorf("top 1000 destinations get %.0f%% of the probes, want about 70%%", 100*share)
	}
}
