package main_test

import (
	"net/netip"
	"testing"

	"local/iprbench/common"
)

func TestCorrect(t *testing.T) {
	t.Parallel()
	pfxs := common.RandomRealWorldPrefixes(10_000)
	rt := newTable(pfxs)

	for _, pk := range common.ProbeKinds {
		t.Run(pk.Name, func(t *testing.T) {
			t.Parallel()
			for _, ip := range pk.Fn(1_000, pfxs) {
				wantIdx, wantOK := common.LongestMatch(pfxs, ip)
				pfx := netip.PrefixFrom(ip, ip.BitLen())

				if ok := rt.Encompasses(pfx); ok != wantOK {
					t.Fatalf("Encompasses(%s) = %v, want %v", pfx, ok, wantOK)
				}
				_, val, ok := rt.ParentOf(pfx)
				if ok != wantOK || (ok && int(val) != wantIdx) {
					t.Fatalf("ParentOf(%s) = (%d, %v), want (%d, %v)", pfx, val, ok, wantIdx, wantOK)
				}
			}
		})
	}
}
