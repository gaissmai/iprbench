package common

import (
	"net"
	"net/netip"
)

var Sink any

var IntMap = map[int]string{
	1:         "1",
	2:         "2",
	5:         "5",
	10:        "10",
	20:        "20",
	50:        "50",
	100:       "100",
	500:       "500",
	1_000:     "1_000",
	10_000:    "10_000",
	50_000:    "50_000",
	100_000:   "100_000",
	200_000:   "200_000",
	500_000:   "500_000",
	1_000_000: "1_000_000",
	2_000_000: "2_000_000",
}

const (
	N    = 1024
	Mask = 1024 - 1
)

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

func AddrsToPfxs(ips []netip.Addr) []netip.Prefix {
	result := make([]netip.Prefix, 0, len(ips))
	for _, ip := range ips {
		pfx := netip.PrefixFrom(ip, ip.BitLen())
		result = append(result, pfx)
	}
	return result
}
