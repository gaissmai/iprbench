package main_test

import (
	"testing"

	"local/iprbench/common"
)

func TestMatchIP(t *testing.T) {
	t.Parallel()
	pfxs := common.RandomRealWorldPrefixes(10_000)

	rt := NewTable()
	for _, route := range pfxs {
		rt.Insert(common.PfxToIPNet(route), nil)
	}

	t.Run("IPv4", func(t *testing.T) {
		t.Parallel()
		for _, netIP := range common.MatchManyIP4(1_000, pfxs) {
			ip := common.AddrToIP(netIP)
			if _, ok := rt.Lookup(ip); !ok {
				t.Fatalf("Contains(%s), expected true, got %v", ip, ok)
			}
		}
	})

	t.Run("IPv6", func(t *testing.T) {
		t.Parallel()
		for _, netIP := range common.MatchManyIP6(1_000, pfxs) {
			ip := common.AddrToIP(netIP)
			if _, ok := rt.Lookup(ip); !ok {
				t.Fatalf("Contains(%s), expected true, got %v", ip, ok)
			}
		}
	})
}

func TestMissIP(t *testing.T) {
	t.Parallel()
	pfxs := common.RandomRealWorldPrefixes(10_000)

	rt := NewTable()
	for _, route := range pfxs {
		rt.Insert(common.PfxToIPNet(route), nil)
	}

	t.Run("IPv4", func(t *testing.T) {
		t.Parallel()
		for _, netIP := range common.MissManyIP4(1_000, pfxs) {
			ip := common.AddrToIP(netIP)
			if _, ok := rt.Lookup(ip); ok {
				t.Fatalf("Contains(%s), expected false, got %v", ip, ok)
			}
		}
	})

	t.Run("IPv6", func(t *testing.T) {
		t.Parallel()
		for _, netIP := range common.MissManyIP6(1_000, pfxs) {
			ip := common.AddrToIP(netIP)
			if _, ok := rt.Lookup(ip); ok {
				t.Fatalf("Contains(%s), expected false, got %v", ip, ok)
			}
		}
	})
}
