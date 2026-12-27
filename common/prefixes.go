package common

import (
	"bufio"
	"compress/gzip"
	"log"
	"maps"
	"math/rand/v2"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
)

// Tier1File is the full table, relative to the directory of each
// implementation, see testdata/README.md.
const Tier1File = "../testdata/prefixes.txt.gz"

// Every generator draws from its own random source with a fixed seed,
// created on each call. So a generator returns the same result for the
// same arguments, independent of which benchmarks run, in which order
// and how often, e.g. with -count or -bench.
const (
	seedShuffle   = 1
	seedUniform4  = 4
	seedUniform6  = 6
	seedTier1Like = 10
	seedRandomV4  = 40
	seedRandomV6  = 60
	seedZipf      = 80
	seedInternal  = 90
)

func newRand(seed, stream uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, stream))
}

// ReadFullTableShuffled reads the prefixes of a full table, one per line,
// gzipped, and returns them in a fixed pseudo-random order.
func ReadFullTableShuffled(pfxFname string) []netip.Prefix {
	ret := readFullTable(pfxFname)
	prng := newRand(seedShuffle, 0)
	prng.Shuffle(len(ret), func(i, j int) {
		ret[i], ret[j] = ret[j], ret[i]
	})
	return ret
}

func readFullTable(pfxFname string) []netip.Prefix {
	file, err := os.Open(pfxFname)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()

	rgz, err := gzip.NewReader(file)
	if err != nil {
		log.Fatal(err)
	}

	var ret []netip.Prefix
	scanner := bufio.NewScanner(rgz)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		ret = append(ret, netip.MustParsePrefix(line))
	}
	if err := scanner.Err(); err != nil {
		log.Fatalf("reading %s: %v", pfxFname, err)
	}
	return ret
}

// --- prefixes distributed like the full table ---------------------------

// Tier1LikePrefixes returns n random prefixes, IPv4 and IPv6 4:1, in a
// fixed pseudo-random order, see Tier1LikePrefixes4 and
// Tier1LikePrefixes6.
func Tier1LikePrefixes(n int) []netip.Prefix {
	return mix(n, Tier1LikePrefixes4, Tier1LikePrefixes6, 1)
}

// Tier1LikePrefixes4 returns n distinct random IPv4 prefixes distributed
// like the IPv4 prefixes of the full table: the length is drawn with the
// weights of the lengths in the table, about 64% /24, and the first octet
// with the weights of the /8 blocks; the rest of the address is random.
// The first k of n are the same as for k.
func Tier1LikePrefixes4(n int) []netip.Prefix {
	return distinct(n, newRand(seedTier1Like, 4), func(prng *rand.Rand) netip.Prefix {
		return tier1Dists().v4.draw(prng)
	})
}

// Tier1LikePrefixes6 returns n distinct random IPv6 prefixes distributed
// like the IPv6 prefixes of the full table: the length is drawn with the
// weights of the lengths in the table, about 46% /48, and the first 16
// bits with the weights of the /16 blocks, only 64 of them are used; the
// rest of the address is random. The first k of n are the same as for k.
func Tier1LikePrefixes6(n int) []netip.Prefix {
	return distinct(n, newRand(seedTier1Like, 6), func(prng *rand.Rand) netip.Prefix {
		return tier1Dists().v6.draw(prng)
	})
}

// dist is the distribution of the prefixes of one IP version: weights of
// the lengths, and of the blocks of the first blockBits bits.
type dist struct {
	is6       bool
	blockBits int
	lens      weighted // prefix length
	blocks    weighted // the first blockBits bits of the address
}

// tier1Dists are the distributions of the full table, computed once.
var tier1Dists = sync.OnceValue(func() struct{ v4, v6 dist } {
	d4 := dist{is6: false, blockBits: 8}
	d6 := dist{is6: true, blockBits: 16}
	lens4, lens6 := map[int]int{}, map[int]int{}
	blocks4, blocks6 := map[int]int{}, map[int]int{}

	for _, pfx := range readFullTable(Tier1File) {
		b := pfx.Addr().AsSlice()
		if pfx.Addr().Is4() {
			lens4[pfx.Bits()]++
			blocks4[int(b[0])]++
		} else {
			lens6[pfx.Bits()]++
			blocks6[int(b[0])<<8|int(b[1])]++
		}
	}
	d4.lens, d4.blocks = newWeighted(lens4), newWeighted(blocks4)
	d6.lens, d6.blocks = newWeighted(lens6), newWeighted(blocks6)
	return struct{ v4, v6 dist }{d4, d6}
})

// draw returns a random prefix of the distribution.
func (d dist) draw(prng *rand.Rand) netip.Prefix {
	bits := d.lens.draw(prng)
	block := d.blocks.draw(prng)

	var addr netip.Addr
	if d.is6 {
		var b [16]byte
		putRandom(prng, b[:])
		b[0], b[1] = byte(block>>8), byte(block)
		addr = netip.AddrFrom16(b)
	} else {
		var b [4]byte
		putRandom(prng, b[:])
		b[0] = byte(block)
		addr = netip.AddrFrom4(b)
	}
	pfx, err := addr.Prefix(bits)
	if err != nil {
		panic(err)
	}
	return pfx
}

// weighted draws values with weights, from cumulative counts.
type weighted struct {
	values []int
	cum    []int // cum[i] is the sum of the weights of values[:i+1]
}

func newWeighted(counts map[int]int) weighted {
	var w weighted
	for _, v := range slices.Sorted(maps.Keys(counts)) {
		total := counts[v]
		if n := len(w.cum); n > 0 {
			total += w.cum[n-1]
		}
		w.values = append(w.values, v)
		w.cum = append(w.cum, total)
	}
	return w
}

func (w weighted) draw(prng *rand.Rand) int {
	r := prng.IntN(w.cum[len(w.cum)-1])
	i, _ := slices.BinarySearch(w.cum, r+1) // first cum >= r+1
	return w.values[i]
}

// --- uniformly distributed prefixes ---------------------------------------

// UniformPrefixes returns n random prefixes, IPv4 and IPv6 4:1, in a fixed
// pseudo-random order, see UniformPrefixes4 and UniformPrefixes6. Unlike
// a real table, the lengths are uniformly distributed and the addresses
// spread over the whole space: a counter-check, not a model.
func UniformPrefixes(n int) []netip.Prefix {
	return mix(n, UniformPrefixes4, UniformPrefixes6, 2)
}

// UniformPrefixes4 returns n distinct random IPv4 prefixes with lengths
// uniformly distributed in /8../28. The first k of n are the same as for
// k.
func UniformPrefixes4(n int) []netip.Prefix {
	return distinct(n, newRand(seedUniform4, 0), func(prng *rand.Rand) netip.Prefix {
		return randomPrefix(prng, false, 8+prng.IntN(28-8+1))
	})
}

// UniformPrefixes6 returns n distinct random IPv6 prefixes in 2000::/3,
// the global unicast space, with lengths uniformly distributed in
// /16../56. The first k of n are the same as for k.
func UniformPrefixes6(n int) []netip.Prefix {
	return distinct(n, newRand(seedUniform6, 0), func(prng *rand.Rand) netip.Prefix {
		return randomPrefix(prng, true, 16+prng.IntN(56-16+1))
	})
}

// --- helpers --------------------------------------------------------------

// mix returns n prefixes, 4/5 from gen4 and 1/5 from gen6, shuffled.
func mix(n int, gen4, gen6 func(int) []netip.Prefix, stream uint64) []netip.Prefix {
	n6 := n / 5
	n4 := n - n6

	ret := make([]netip.Prefix, 0, n)
	ret = append(ret, gen4(n4)...)
	ret = append(ret, gen6(n6)...)

	prng := newRand(seedShuffle, stream<<32|uint64(n))
	prng.Shuffle(len(ret), func(i, j int) {
		ret[i], ret[j] = ret[j], ret[i]
	})
	return ret
}

// InternalPrefixes returns n random IPv4 prefixes in 10.0.0.0/8 and n IPv6
// prefixes in fd12:3456:789a::/48, a network of unique local addresses: the
// internal routes a router has beside the full table, which has none of
// them. 30% are loopbacks and 30% links, the others are subnets.
//
// Internal networks with addresses of a public prefix would not change
// Contains: the full table covers them already.
func InternalPrefixes(n int) []netip.Prefix {
	net4 := netip.MustParsePrefix("10.0.0.0/8")
	net6 := netip.MustParsePrefix("fd12:3456:789a::/48")

	var pfxs []netip.Prefix
	for _, l := range []struct {
		net              netip.Prefix
		percent          int
		minBits, maxBits int
	}{
		{net4, 30, 32, 32},
		{net4, 30, 30, 31},
		{net4, 20, 25, 29},
		{net4, 20, 24, 24},
		{net6, 30, 128, 128},
		{net6, 30, 127, 127},
		{net6, 40, 64, 64},
	} {
		prng := newRand(seedInternal, uint64(l.minBits))
		pfxs = append(pfxs, distinct(n*l.percent/100, prng, func(prng *rand.Rand) netip.Prefix {
			bits := l.minBits + prng.IntN(l.maxBits-l.minBits+1)
			return netip.PrefixFrom(randomAddrIn(prng, l.net), bits).Masked()
		})...)
	}
	return pfxs
}

// distinct draws prefixes with gen until it has n distinct ones.
func distinct(n int, prng *rand.Rand, gen func(*rand.Rand) netip.Prefix) []netip.Prefix {
	set := make(map[netip.Prefix]struct{}, n)
	pfxs := make([]netip.Prefix, 0, n)
	for len(pfxs) < n {
		pfx := gen(prng)
		if _, ok := set[pfx]; !ok {
			set[pfx] = struct{}{}
			pfxs = append(pfxs, pfx)
		}
	}
	return pfxs
}

// randomPrefix returns a random prefix of the given length, IPv6 ones in
// 2000::/3.
func randomPrefix(prng *rand.Rand, is6 bool, bits int) netip.Prefix {
	pfx, err := randomAddr(prng, is6).Prefix(bits)
	if err != nil {
		panic(err)
	}
	return pfx
}

// randomAddr returns a random IPv4 address, or a random IPv6 address in
// 2000::/3.
func randomAddr(prng *rand.Rand, is6 bool) netip.Addr {
	if !is6 {
		var b [4]byte
		putRandom(prng, b[:])
		return netip.AddrFrom4(b)
	}
	var b [16]byte
	putRandom(prng, b[:])
	b[0] = 0x20 | b[0]&0x1f // 001x_xxxx: 2000::/3
	return netip.AddrFrom16(b)
}

func putRandom(prng *rand.Rand, b []byte) {
	for i := range b {
		b[i] = byte(prng.Uint32())
	}
}

// CorrectnessRoutes are the routes of the correctness tests: prefixes
// distributed like the full table and uniformly distributed ones, which
// add short and nested prefixes, without duplicates.
func CorrectnessRoutes() []netip.Prefix {
	seen := map[netip.Prefix]bool{}
	var out []netip.Prefix
	for _, pfx := range append(Tier1LikePrefixes(8_000), UniformPrefixes(2_000)...) {
		if !seen[pfx] {
			seen[pfx] = true
			out = append(out, pfx)
		}
	}
	return out
}
