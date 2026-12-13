package common

import (
	"bufio"
	"compress/gzip"
	"log"
	"math/rand/v2"
	"net/netip"
	"os"
	"strings"
)

// Every generator draws from its own random source with a fixed seed,
// created on each call. So a generator returns the same result for the
// same arguments, independent of which benchmarks run, in which order
// and how often, e.g. with -count or -bench.
const (
	seedShuffle  = 1
	seedPrefix4  = 4
	seedPrefix6  = 6
	seedRandomV4 = 40
	seedRandomV6 = 60
	seedZipf     = 80
)

func newRand(seed, stream uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, stream))
}

// ReadFullTableShuffled reads the prefixes of a full table, one per line,
// gzipped, and returns them in a fixed pseudo-random order.
func ReadFullTableShuffled(pfxFname string) []netip.Prefix {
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

	prng := newRand(seedShuffle, 0)
	prng.Shuffle(len(ret), func(i, j int) {
		ret[i], ret[j] = ret[j], ret[i]
	})
	return ret
}

// RandomRealWorldPrefixes returns n random prefixes, IPv4 and IPv6 4:1,
// in a fixed pseudo-random order, see RandomRealWorldPrefixes4 and
// RandomRealWorldPrefixes6.
func RandomRealWorldPrefixes(n int) []netip.Prefix {
	n6 := n / 5
	n4 := n - n6

	ret := make([]netip.Prefix, 0, n)
	ret = append(ret, RandomRealWorldPrefixes4(n4)...)
	ret = append(ret, RandomRealWorldPrefixes6(n6)...)

	prng := newRand(seedShuffle, uint64(n))
	prng.Shuffle(len(ret), func(i, j int) {
		ret[i], ret[j] = ret[j], ret[i]
	})
	return ret
}

// RandomRealWorldPrefixes4 returns n distinct random IPv4 prefixes with
// lengths uniformly distributed in /8../28. The first k of n are the
// same as for k.
func RandomRealWorldPrefixes4(n int) []netip.Prefix {
	prng := newRand(seedPrefix4, 0)
	set := make(map[netip.Prefix]struct{}, n)
	pfxs := make([]netip.Prefix, 0, n)

	for len(pfxs) < n {
		pfx := randomPrefix(prng, false, 8+prng.IntN(28-8+1))
		if _, ok := set[pfx]; !ok {
			set[pfx] = struct{}{}
			pfxs = append(pfxs, pfx)
		}
	}
	return pfxs
}

// RandomRealWorldPrefixes6 returns n distinct random IPv6 prefixes in
// 2000::/3, the global unicast space, with lengths uniformly distributed
// in /16../56. The first k of n are the same as for k.
func RandomRealWorldPrefixes6(n int) []netip.Prefix {
	prng := newRand(seedPrefix6, 0)
	set := make(map[netip.Prefix]struct{}, n)
	pfxs := make([]netip.Prefix, 0, n)

	for len(pfxs) < n {
		pfx := randomPrefix(prng, true, 16+prng.IntN(56-16+1))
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
