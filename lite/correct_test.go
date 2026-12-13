package main_test

import (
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
				_, wantOK := common.LongestMatch(pfxs, ip)
				if ok := rt.Contains(ip); ok != wantOK {
					t.Fatalf("Contains(%s) = %v, want %v", ip, ok, wantOK)
				}
			}
		})
	}
}
