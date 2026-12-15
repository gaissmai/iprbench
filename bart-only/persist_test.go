package main_test

import (
	"strconv"
	"testing"

	"local/iprbench/common"
)

// BenchmarkPersist makes a new version of the full table with one
// prefix more or less, the old version stays as it is: the cost of a
// single update when readers must not see a change in place. op/s are
// the updates per second, allocs/op show what each copies.
func BenchmarkPersist(b *testing.B) {
	rt := tier1Table()
	for _, v := range versions {
		ins := newPrefixes(v.is6)
		b.Run("data=tier1/"+v.name+"/op=InsertPersist", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				common.Sink = rt.InsertPersist(ins[i&(poolSize-1)], 0)
			}
		})

		del := oldPrefixes(v.is6)
		b.Run("data=tier1/"+v.name+"/op=DeletePersist", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				common.Sink = rt.DeletePersist(del[i&(poolSize-1)])
			}
		})
	}
}

// BenchmarkTxn inserts a batch of new prefixes into the full
// table, as a chain of persistent updates and as one transaction. Both
// give a new version and leave the old one as it is; a transaction copies
// every node at most once. The time is per update.
func BenchmarkTxn(b *testing.B) {
	rt := tier1Table()
	for _, v := range versions {
		ins := newPrefixes(v.is6)
		for _, batch := range []int{1, 10, 100, 1000} {
			name := "data=tier1/" + v.name + "/batch=" + strconv.Itoa(batch)

			b.Run(name+"/op=persist", func(b *testing.B) {
				b.ReportAllocs()
				k := 0
				for b.Loop() {
					t := rt
					for range batch {
						t = t.InsertPersist(ins[k&(poolSize-1)], 0)
						k++
					}
					common.Sink = t
				}
				perUpdate(b, batch)
			})

			b.Run(name+"/op=txn", func(b *testing.B) {
				b.ReportAllocs()
				k := 0
				for b.Loop() {
					tx := rt.Txn()
					for range batch {
						tx.Insert(ins[k&(poolSize-1)], 0)
						k++
					}
					common.Sink = tx.Commit()
				}
				perUpdate(b, batch)
			})
		}
	}
}

// perUpdate reports the time per update instead of per batch.
func perUpdate(b *testing.B, batch int) {
	b.ReportMetric(float64(b.Elapsed())/float64(b.N)/float64(batch), "ns/update")
	b.ReportMetric(0, "ns/op")
}

// TestTxnEqualsPersist checks that a transaction gives the same table as
// the chain of persistent updates, and that both leave the full table as
// it was.
func TestTxnEqualsPersist(t *testing.T) {
	rt := tier1Table()
	size := rt.Size()
	ins := newPrefixes(false)[:1000]
	del := oldPrefixes(true)[:1000]

	p := rt
	tx := rt.Txn()
	for i := range ins {
		p = p.InsertPersist(ins[i], uint32(i)).DeletePersist(del[i])
		tx.Insert(ins[i], uint32(i))
		tx.Delete(del[i])
	}
	got := tx.Commit()

	if !got.Equal(p) {
		t.Error("Txn and the chain of persistent updates differ")
	}
	if got.Size() != size {
		t.Errorf("size after 1000 inserts and 1000 deletes: %d, want %d", got.Size(), size)
	}
	if rt.Size() != size {
		t.Errorf("the full table changed: size %d, want %d", rt.Size(), size)
	}
}
