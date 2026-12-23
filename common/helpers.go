package common

import (
	"net"
	"net/netip"
	"runtime"
	"strconv"
)

var Sink any

// Count formats a number of routes for the benchmark names: 1k, 10k, 1M.
func Count(k int) string {
	switch {
	case k >= 1_000_000 && k%1_000_000 == 0:
		return strconv.Itoa(k/1_000_000) + "M"
	case k >= 1_000 && k%1_000 == 0:
		return strconv.Itoa(k/1_000) + "k"
	}
	return strconv.Itoa(k)
}

// SizeRoutes are the table sizes of the size benchmarks.
var SizeRoutes = []int{1_000, 10_000, 100_000, 200_000, 500_000, 1_000_000}

// HeapDelta returns the bytes that build leaves on the heap: build must
// store what it builds in a variable the caller keeps alive, and drop
// everything else, e.g. a builder.
func HeapDelta(build func()) float64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&before)
	build()
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&after)
	return float64(int64(after.HeapAlloc) - int64(before.HeapAlloc))
}

func IPis4(ip net.IP) bool {
	return ip.To4() != nil
}

func IPis6(ip net.IP) bool {
	return ip.To4() == nil && ip.To16() != nil
}

func AddrToIP(addr netip.Addr) net.IP {
	return net.IP(addr.AsSlice())
}

func AddrsToIPs(addrs []netip.Addr) []net.IP {
	result := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		ip := net.IP(addr.AsSlice())
		result = append(result, ip)
	}
	return result
}

func PfxToIPNet(p netip.Prefix) net.IPNet {
	return net.IPNet{
		IP:   p.Addr().AsSlice(),
		Mask: net.CIDRMask(p.Bits(), p.Addr().BitLen()),
	}
}

func PfxsToIPNets(pfxs []netip.Prefix) []net.IPNet {
	result := make([]net.IPNet, 0, len(pfxs))
	for _, p := range pfxs {
		result = append(result, PfxToIPNet(p))
	}
	return result
}

func AddrsToPfxs(ips []netip.Addr) []netip.Prefix {
	result := make([]netip.Prefix, 0, len(ips))
	for _, ip := range ips {
		pfx := netip.PrefixFrom(ip, ip.BitLen())
		result = append(result, pfx)
	}
	return result
}

// Must returns v, it panics if err is not nil; for builders that return
// the finished table with an error.
func Must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
