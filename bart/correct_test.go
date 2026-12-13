package main_test

import (
	"testing"

	"local/iprbench/common"

	"github.com/gaissmai/bart"
)

func TestMatchIP(t *testing.T) {
	t.Parallel()
	pfxs := common.RandomRealWorldPrefixes(10_000)

	rt := new(bart.Table[any])
	for _, route := range pfxs {
		rt.Insert(route, nil)
	}

	t.Run("IPv4", func(t *testing.T) {
		t.Parallel()
		for _, ip := range common.MatchManyIP4(1_000, pfxs) {
			if ok := rt.Contains(ip); !ok {
				t.Fatalf("Contains(%s), expected true, got %v", ip, ok)
			}
		}
	})

	t.Run("IPv6", func(t *testing.T) {
		t.Parallel()
		for _, ip := range common.MatchManyIP6(1_000, pfxs) {
			if ok := rt.Contains(ip); !ok {
				t.Fatalf("Contains(%s), expected true, got %v", ip, ok)
			}
		}
	})
}

func TestMissIP(t *testing.T) {
	t.Parallel()
	pfxs := common.RandomRealWorldPrefixes(10_000)

	rt := new(bart.Table[any])
	for _, route := range pfxs {
		rt.Insert(route, nil)
	}

	t.Run("IPv4", func(t *testing.T) {
		t.Parallel()
		for _, ip := range common.MissManyIP4(1_000, pfxs) {
			if ok := rt.Contains(ip); ok {
				t.Fatalf("Contains(%s), expected false, got %v", ip, ok)
			}
		}
	})

	t.Run("IPv6", func(t *testing.T) {
		t.Parallel()
		for _, ip := range common.MissManyIP6(1_000, pfxs) {
			if ok := rt.Contains(ip); ok {
				t.Fatalf("Contains(%s), expected false, got %v", ip, ok)
			}
		}
	})
}
