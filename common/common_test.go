package common

import (
	"math/rand/v2"
	"net/netip"
	"slices"
	"testing"
)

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
	routes := Tier1LikePrefixes(10_000)

	gens := map[string]func(int, []netip.Prefix) []netip.Addr{
		"MatchIP4": MatchManyIP4,
		"MatchIP6": MatchManyIP6,
		"MissIP4":  MissManyIP4,
		"MissIP6":  MissManyIP6,
	}
	for name, gen := range gens {
		first := gen(1_000, routes)

		// other generators in between must not change the result
		_ = Tier1LikePrefixes(100)
		for _, other := range gens {
			_ = other(10, routes)
		}

		// equal routes in another backing array: another cache key, so
		// the probes are generated again, not taken from the cache
		if second := gen(1_000, slices.Clone(routes)); !slices.Equal(first, second) {
			t.Errorf("%s: equal arguments give other probes", name)
		}
	}

	// the generators themselves, bypassing the cache
	for _, is6 := range []bool{false, true} {
		if !slices.Equal(matchMany(1_000, routes, is6), matchMany(1_000, routes, is6)) {
			t.Errorf("matchMany(is6=%v): two calls differ", is6)
		}
		if !slices.Equal(missMany(1_000, routes, is6), missMany(1_000, routes, is6)) {
			t.Errorf("missMany(is6=%v): two calls differ", is6)
		}
	}
	base := matchMany(1_000, routes, false)
	if !slices.Equal(zipfOf(base, 1_000), zipfOf(base, 1_000)) {
		t.Error("zipfOf: two calls differ")
	}

	if !slices.Equal(Tier1LikePrefixes(1_000), Tier1LikePrefixes(1_000)) {
		t.Error("Tier1LikePrefixes: two calls differ")
	}
}

func TestProbeCache(t *testing.T) {
	t.Parallel()
	routes := Tier1LikePrefixes(5_000)
	same := func(a, b []netip.Addr) bool { return len(a) > 0 && &a[0] == &b[0] }

	// the same routes slice and size: the cached set itself
	if !same(MatchManyIP4(100, routes), MatchManyIP4(100, routes)) {
		t.Error("MatchManyIP4: the same arguments don't reuse the cached set")
	}
	if !same(ProbesFor(ProbeKinds[0], ModeZipf, routes), ProbesFor(ProbeKinds[0], ModeZipf, routes)) {
		t.Error("ProbesFor zipf: the same arguments don't reuse the cached set")
	}

	// another size, another backing array of the routes: another set
	if same(MatchManyIP4(100, routes), MatchManyIP4(200, routes)) {
		t.Error("MatchManyIP4: another size reuses the cached set")
	}
	if same(MatchManyIP4(100, routes), MatchManyIP4(100, slices.Clone(routes))) {
		t.Error("MatchManyIP4: another routes slice reuses the cached set")
	}
}

func TestUniformPrefixes(t *testing.T) {
	t.Parallel()
	p4 := UniformPrefixes4(10_000)
	p6 := UniformPrefixes6(10_000)

	if !slices.Equal(UniformPrefixes4(1_000), p4[:1_000]) {
		t.Error("UniformPrefixes4: first k of n differ from k")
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

	all := UniformPrefixes(10_000)
	var n6 int
	for _, pfx := range all {
		if pfx.Addr().Is6() {
			n6++
		}
	}
	if len(all) != 10_000 || n6 != 2_000 {
		t.Errorf("UniformPrefixes(10_000): %d prefixes, %d IPv6, want 10000, 2000", len(all), n6)
	}
}

func TestInternalPrefixes(t *testing.T) {
	t.Parallel()
	const n = 1_000
	pfxs := InternalPrefixes(n)
	if len(pfxs) != 2*n || len(filterVersion(pfxs, true)) != n {
		t.Fatalf("%d prefixes, %d IPv6, want %d, %d", len(pfxs), len(filterVersion(pfxs, true)), 2*n, n)
	}
	seen := map[netip.Prefix]bool{}
	for _, pfx := range pfxs {
		if !pfx.Addr().IsPrivate() || pfx != pfx.Masked() || seen[pfx] {
			t.Fatalf("bad internal prefix %s", pfx)
		}
		seen[pfx] = true
	}
}

func TestProbesAgainstBruteForce(t *testing.T) {
	t.Parallel()
	routes := Tier1LikePrefixes(2_000)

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
	routes := append(Tier1LikePrefixes(2_000),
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
	pfxs := ReadFullTableShuffled(Tier1File)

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

	if !slices.Equal(pfxs[:100], ReadFullTableShuffled(Tier1File)[:100]) {
		t.Error("ReadFullTableShuffled: two calls differ")
	}
	if slices.IsSortedFunc(pfxs[:100], func(a, b netip.Prefix) int { return a.Addr().Compare(b.Addr()) }) {
		t.Error("ReadFullTableShuffled: not shuffled")
	}
}

func TestModes(t *testing.T) {
	t.Parallel()
	for _, modes := range [][]Mode{ModesTier1Contains, ModesTier1Lookup, ModesTier1Like} {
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
	routes := Tier1LikePrefixes(10_000)
	pk := ProbeKinds[0]
	base := pk.Fn(ModeZipf.Probes, routes)
	probes := ProbesFor(pk, ModeZipf, routes)

	if len(probes) != ModeZipf.Probes {
		t.Fatalf("%d zipf probes, want %d", len(probes), ModeZipf.Probes)
	}
	// equal routes in another backing array: generated again
	if !slices.Equal(probes, ProbesFor(pk, ModeZipf, slices.Clone(routes))) {
		t.Error("equal arguments give other zipf probes")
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

func TestTier1LikePrefixes(t *testing.T) {
	t.Parallel()
	p4 := Tier1LikePrefixes4(100_000)
	p6 := Tier1LikePrefixes6(100_000)

	if !slices.Equal(Tier1LikePrefixes4(1_000), p4[:1_000]) {
		t.Error("Tier1LikePrefixes4: first k of n differ from k")
	}

	// the blocks and lengths of the full table
	blocks4, blocks6 := map[byte]bool{}, map[[2]byte]bool{}
	for _, pfx := range ReadFullTableShuffled(Tier1File) {
		b := pfx.Addr().AsSlice()
		if pfx.Addr().Is4() {
			blocks4[b[0]] = true
		} else {
			blocks6[[2]byte{b[0], b[1]}] = true
		}
	}

	seen := map[netip.Prefix]bool{}
	var n24, n48 int
	for _, pfx := range p4 {
		if !pfx.Addr().Is4() || pfx != pfx.Masked() || seen[pfx] {
			t.Fatalf("bad or duplicate IPv4 prefix %s", pfx)
		}
		seen[pfx] = true
		// a prefix shorter than /8 may have lost bits of its block
		if pfx.Bits() >= 8 && !blocks4[pfx.Addr().As4()[0]] {
			t.Fatalf("%s: /8 block not in the full table", pfx)
		}
		if pfx.Bits() == 24 {
			n24++
		}
	}
	for _, pfx := range p6 {
		if !pfx.Addr().Is6() || pfx != pfx.Masked() || seen[pfx] {
			t.Fatalf("bad or duplicate IPv6 prefix %s", pfx)
		}
		seen[pfx] = true
		b := pfx.Addr().As16()
		if pfx.Bits() >= 16 && !blocks6[[2]byte{b[0], b[1]}] {
			t.Fatalf("%s: /16 block not in the full table", pfx)
		}
		if pfx.Bits() == 48 {
			n48++
		}
	}

	// about 63.8% /24 and 45.8% /48 in the full table, see testdata;
	// duplicates are dropped, which thins out the short lengths a little
	if share := float64(n24) / float64(len(p4)); share < 0.60 || share > 0.68 {
		t.Errorf("Tier1LikePrefixes4: %.1f%% /24, want about 64%%", 100*share)
	}
	if share := float64(n48) / float64(len(p6)); share < 0.42 || share > 0.50 {
		t.Errorf("Tier1LikePrefixes6: %.1f%% /48, want about 46%%", 100*share)
	}
}

// TestShuffle checks that the LCG of a shuffled mode draws indexes below
// Probes, every one of them, without a short period.
func TestShuffle(t *testing.T) {
	for _, m := range []Mode{ModeWarm, {Name: "big", Probes: 1 << 20, Shuffle: true}} {
		seen := make([]int, m.Probes)
		shift, x := m.Shift(), uint32(1)
		for range 16 * m.Probes {
			x = LCG(x)
			i := x >> shift
			if int(i) >= m.Probes {
				t.Fatalf("%s: index %d >= %d", m.Name, i, m.Probes)
			}
			seen[i]++
		}
		for i, n := range seen {
			if n == 0 || n > 64 {
				t.Fatalf("%s: index %d drawn %d times in %d draws", m.Name, i, n, 16*m.Probes)
			}
		}
	}
}
