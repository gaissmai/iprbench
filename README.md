# TODO, work in progress

# iprbench
comparing benchmarks for some golang IP routing table implementations:

```
	github.com/gaissmai/bart.Table
	github.com/gaissmai/bart.Lite
	github.com/gaissmai/bart.Frozen
	github.com/gaissmai/bart.LiteFrozen
	github.com/aromatt/netipds
	github.com/netstar-labs/cidr.Table
	github.com/netstar-labs/cidr.Set
	github.com/k-sone/critbitgo
	github.com/kentik/patricia
```

`github.com/Asphaltt/lpmtrie` was removed: it returns wrong results. When a prefix is
inserted after a more specific one inside it, e.g. 61.0.0.0/9 after 61.105.178.0/24,
lookups find the shorter prefix only for addresses at its start, 61.124.26.168 is a miss.

## test data

The **Tier1** prefix test records, 1,079,475 IPv4 and 263,049 IPv6 routes, are a snapshot
of the full Internet routing table of [bgp.tools](https://bgp.tools), used with their
permission, see [testdata](testdata/README.md). It is the same table as in the tests and
benchmarks of bart.

The **Tier1Like** test sets are random prefixes distributed like the full table: the
length is drawn with the weights of the lengths in Tier1, about 64% /24 for IPv4 and 46%
/48 for IPv6, and the first octet of IPv4 and the first 16 bits of IPv6 with the weights of
these blocks in Tier1; the rest of the address is random. The weights are computed from the
Tier1 file, they follow it on a refresh. Mixed sets hold 4 parts IPv4 to 1 part IPv6, about
the ratio in Tier1. They model the full table only partly: real prefixes cluster within the
blocks as well, which a trie with shared nodes profits from. With 1M prefixes, bart.Table
needs about 38 bytes per route on Tier1Like and 30 on Tier1, netipds 65 and 66.

The **Uniform** set, uniformly distributed lengths, /8-28 for IPv4 and /16-56 for IPv6 in
2000::/3, and addresses spread over the whole space, unlike any real table, is a
counter-check for the memory, and adds short and nested prefixes to the correctness tests.

The probe addresses are generated independently of the implementations under test: a
matching address is drawn uniformly from inside a random route, a missing address uniformly
from the address space (IPv6: 2000::/3) and checked against the coverage of the routes. All
test sets are generated with fixed seeds, so every run, and every implementation, gets the
same prefixes and probes.

## what is measured

Two lookups are measured, each only where an implementation has it:

- **Contains** reports whether any route matches an address: `Contains` of bart.Table,
  bart.Lite, bart.Frozen and bart.LiteFrozen, `Contains` of cidr.Set, `ContainedIP` of
  critbitgo, `Encompasses` of netipds.
- **Lookup** returns the value of the longest matching route: `Lookup` of bart.Table and
  bart.Frozen and cidr.Table, `MatchIP` of critbitgo, `ParentOf` of netipds,
  `FindDeepestTag` of kentik/patricia.

On the full table, the lookups run in four modes, after the cache sweep of bart:

- **warm**: 1Ki probes, independent lookups; the touched nodes stay in the caches. The
  next probe is drawn at random for every lookup: in a fixed order the branch predictor
  learns the 1Ki lookups by heart and the CPU runs ahead along the predicted paths, see
  below.
- **cold**: 1Mi probes, independent lookups, spread over the whole table; the CPU may
  overlap their cache misses, this is the throughput.
- **zipf**: 1Mi probes drawn from the probes of cold with a Zipf distribution, s = 1.1: few
  destinations get most of the lookups, as in real traffic; the top 100 get about half, the
  top 1000 about 70%. Independent lookups, between warm and cold: the hot paths stay in the
  caches, the long tail doesn't.
- **chase**: the same 1Mi probes, the index of the next probe depends on the value found
  by the lookup, every lookup waits for the previous one; this is the latency. It runs only
  for Lookup and only for matching probes: Contains and a miss have no value to depend on,
  and a dependency on the found/not-found result breaks, the CPU predicts it.

On the Tier1Like sets, up to 100k prefixes, the lookups run warm only.

Why warm draws its probes at random: a binary search over 1M sorted ranges, 20 dependent
loads, with the same 1Ki probes in the caches, on an AMD EPYC 9275F:

| | fixed order | random order |
|---|---:|---:|
| with branches | 18 ns | 124 ns |
| without branches | 85 ns | 80 ns |

Without branches the CPU can't run ahead, 80 ns is the price of 20 dependent loads. With
branches and a fixed order it learns the sequence and overlaps the loads; in a random order
it mispredicts about every second step. Real traffic has hot destinations, but no sequence
of lookups that repeats, so warm measured the branch predictor more than the table, above
all for code with many data-dependent branches. cold, zipf and chase run through 1Mi probes
in order, too many to learn.

Besides:

- **size**: the memory per route of the tables.
- **parallel**: read-only lookups from GOMAXPROCS goroutines on one shared table, with the
  probes of the cold mode, run with `-cpu=1,2,4`; for others `make -B parallel CPUS=1,2,4,8`,
  the `-B` runs them again even if `parallel.bm` files exist.
- **build**: the time per route to build the table under test from the full table, from
  empty to ready for lookups, the snapshot of netipds, the `Freeze` of bart.Frozen,
  cidr.Table and cidr.Set, and `AggregatePersist` and `Freeze` of bart.LiteFrozen included.
- **update**: the time per route to insert and delete the Tier1Like sets, and to delete all
  routes of the full table.

What only bart has is measured in [bart-only](bart-only), on the full table:

- **persist**: a new version with one prefix more or less, `InsertPersist` and
  `DeletePersist`; the old version stays as it is.
- **txn**: batches of 1 to 1000 inserts, as a chain of persistent updates and as one
  transaction, the time per update.
- **freeze**: `Freeze` of bart.Table and bart.Lite, the time per route.
- **rcu**: lookups from GOMAXPROCS goroutines through an atomic pointer, without a writer,
  with a writer publishing up to 10,000 persistent updates per second, and with one
  publishing as many as it manages.

bart.Frozen and bart.LiteFrozen are immutable copies of a bart.Table and a bart.Lite, made
by `Freeze`: they have no update benchmarks, and their memory is measured without the
table they are made from. bart.Fast is gone, it is an alias of bart.Table now.

The Lite is aggregated with `AggregatePersist` before `Freeze`, as a user who wants the
smallest frozen copy would do. bart.LiteFrozen only has `Contains`, so the aggregated
prefixes give the same answers: on Tier1 they are about a fifth, 257,661 of 1,342,524, as
cidr.Set merges the routes into ranges. The bart.Table for bart.Frozen is not aggregated:
there a prefix may only be merged with or dropped below one of equal value, else `Lookup`
would change. Here every route has a value of its own, its index, so nothing could be
aggregated. In a real table with few distinct values, e.g. next hops, it would gain.

cidr.Table and cidr.Set of netstar-labs are immutable too, made by `Freeze` of their
builders: no update benchmarks, the memory is measured without the builder. They store no
trie, but sorted address ranges, a lookup is a binary search. cidr.Table resolves the
nesting into disjoint ranges with the value of the longest match, it has only `Lookup`;
cidr.Set merges the routes into the ranges they cover, it has only `Contains`. They are in
the directories netstar-cidr and netstar-cidr-set.

All tables store a `uint32` per route, e.g. an index of a next hop; critbitgo stores its
values as `interface{}`. netipds is measured as the immutable `PrefixMap`, its builder is
dropped before the memory is measured. critbitgo takes `net.IP` and `net.IPNet`, netipds
looks up `/32` and `/128` prefixes: the probes are converted before the measurement.

## results

Measured on 2026-12-13, AMD EPYC 9275F with 4 vCPUs (L2 2 MiB per core, L3 64 MiB),
go1.26.0, `GOAMD64=v3`, iprbench f42f06c. Versions: bart v0.30.1-0.20261213094852-666508f81332
(main before v0.31.0), netipds v0.1.11, critbitgo v1.4.0, kentik/patricia v1.2.2. Medians
of 10 runs for the lookups, of 6 for the rest; the full output of `make all` gives the
confidence intervals. The numbers of one machine, measure on your own. cidr.Table and
cidr.Set were added after this run, they are not in the tables yet, bart.LiteFrozen was
frozen without `AggregatePersist` in it, and warm ran its probes in a fixed order.

**Lookup** with value on the full table, ns per lookup, matching probes:

| IPv4 | warm | cold | zipf | chase |
|---|---:|---:|---:|---:|
| bart.Table | 13.1 | 35.7 | 24.6 | 78.8 |
| bart.Frozen | 8.4 | 23.2 | 19.2 | 50.4 |
| netipds | 94.5 | 360.1 | 155.4 | 366.8 |
| kentik/patricia | 317.3 | 857.8 | 349.0 | 894.6 |
| critbitgo | 330.4 | 972.8 | 379.6 | 997.6 |

| IPv6 | warm | cold | zipf | chase |
|---|---:|---:|---:|---:|
| bart.Table | 27.5 | 60.1 | 47.0 | 102.6 |
| bart.Frozen | 18.0 | 42.9 | 34.0 | 68.6 |
| netipds | 105.3 | 201.4 | 127.6 | 198.0 |
| kentik/patricia | 278.1 | 470.2 | 274.1 | 455.5 |
| critbitgo | 343.0 | 632.9 | 348.1 | 819.7 |

**Contains** on the full table, ns per lookup, matching probes:

| | IPv4 warm | IPv4 cold | IPv4 zipf | IPv6 warm | IPv6 cold | IPv6 zipf |
|---|---:|---:|---:|---:|---:|---:|
| bart.Table | 8.2 | 18.7 | 15.9 | 15.3 | 37.5 | 31.7 |
| bart.Lite | 8.7 | 19.8 | 17.1 | 16.0 | 37.9 | 33.8 |
| bart.Frozen | 5.7 | 16.8 | 14.6 | 12.9 | 28.9 | 26.4 |
| bart.LiteFrozen | 5.8 | 16.7 | 14.4 | 12.1 | 28.5 | 24.9 |
| netipds | 45.7 | 214.6 | 110.0 | 44.1 | 115.0 | 81.8 |
| critbitgo | 292.3 | 937.9 | 355.3 | 286.4 | 607.5 | 290.1 |

**Memory**, bytes per route, 1M routes:

| | Tier1 | Tier1Like | Uniform |
|---|---:|---:|---:|
| bart.Table | 30.5 | 38.2 | 40.5 |
| bart.Lite | 25.6 | 32.7 | 34.0 |
| bart.Frozen | 14.5 | 21.3 | 27.5 |
| bart.LiteFrozen | 10.5 | 16.6 | 21.9 |
| netipds | 65.9 | 64.7 | 53.9 |
| critbitgo | 115.4 | 115.5 | 115.5 |
| kentik/patricia | 132.7 | 132.7 | 132.7 |

For small tables bart.Frozen and bart.LiteFrozen need more memory per route than this
table suggests, at 10,000 routes even more than bart.Table: from 1,024 prefixes of an IP
version on, they hold a direct pointing over the first 16 bits, a fixed 512 KiB per IP
version. Up to some 50,000 prefixes that is the larger part of the frozen table, at 1M
routes about 5%. It makes the lookups faster at every size.

**Build and update**, ns per route: build of the full table, delete of all its routes, and
insert of 200k Tier1Like routes:

| | build Tier1 | delete Tier1 | insert 200k |
|---|---:|---:|---:|
| bart.Table | 160 | 128 | 158 |
| bart.Lite | 131 | 112 | 144 |
| bart.Frozen | 180 | | |
| bart.LiteFrozen | 137 | | |
| netipds | 812 | 592 | 304 |
| critbitgo | 1228 | 609 | 419 |
| kentik/patricia | 773 | 1119 | 391 |

**What only bart has**, on the full table:

- a persistent insert takes about 5.3 µs for IPv4 and 2.9 µs for IPv6, 10 and 5 KiB per
  update; in a transaction of 1000 inserts 1.6 µs and 0.6 µs per update, at a quarter and
  a seventh of the memory.
- `Freeze` takes about 30 ns per route, of Table and of Lite.
- lookups through an atomic pointer on 4 CPUs take 9.5 ns for IPv4 without a writer,
  10.4 ns with 10,000 persistent updates per second and 34.5 ns with a writer at full
  speed, about 140,000 updates per second.

Some observations, with the caveat of one machine:

- On the full table, bart.Table looks up IPv4 about 5 to 10 times faster than netipds and
  11 to 27 times faster than kentik/patricia and critbitgo, depending on the mode;
  bart.Frozen takes up to a third less time again. For IPv6 the gap to netipds is smaller,
  2 to 4 times.
- With skewed traffic (zipf) the gap narrows: the binary tries gain most when the hot
  destinations come back and their long paths stay in the caches.
- The cold lookups of bart overlap their few cache misses, chase is about twice as slow as
  cold. For netipds, kentik/patricia and critbitgo cold and chase are about the same: their
  lookups are long chains of dependent loads.
- The parallel lookups scale with the 4 CPUs of the machine for all implementations, the
  runs with 8 goroutines gain nothing more.

## make your own benchmarks

```
  $ # IMPORTANT: set the proper cpu feature flags for amd64, e.g.
  $ export GOAMD64=v3

  $ make dep
  $ make -B all   # takes some time!
```

`make` writes the results of each implementation into its directory, `lpm.bm`, `size.bm`,
`parallel.bm`, `build.bm` and `update.bm`, those of bart-only into `bart-only.bm`, and
prints one table per kind, all implementations side by side, compared with bart.Table in
the first column, made with
[benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat). The `.bm` files are not
part of the repository: they depend on the machine, measure on your own.

The benchmark names are key=value pairs, e.g.
`Lookup/lib=bart/data=tier1/ip=4/probe=match/mode=cold` or
`Size/lib=netipds/data=tier1like/ip=6/n=100k`:

| key | values |
|---|---|
| `lib` | the implementation, the directory |
| `data` | `tier1`, `tier1like`, `uniform` |
| `n` | the number of routes of a `tier1like` or `uniform` set |
| `ip` | `4`, `6`, `all` |
| `probe` | `match`, `miss` |
| `mode` | `warm`, `cold`, `zipf`, `chase` |

So benchstat can cut the tables with `-row`, `-col` and `-filter`; `BS` passes options to
the tables of make:

```
  $ # the cold, zipf ... modes as rows, IPv4 hits on the full table
  $ make lpm BS="-row /mode -filter '.name:Lookup /data:tier1 /ip:4 /probe:match'"

  $ # the implementations as rows, the modes as columns
  $ go tool benchstat -ignore .file,pkg -col /mode -row /lib \
      -filter '.name:Contains /data:tier1 /ip:6 /probe:miss' */lpm.bm
```

The benchmarks and tests of all implementations are generated from one set of templates,
[gen](gen/main.go): an implementation is described by a few expressions, how to insert,
delete and look up. The generated code calls the methods directly, no interfaces, no
function values and no generics in the measurement. After a change, run `make gen`; a test
fails if a generated file is out of date.


## Credit

The full Internet routing table used by the benchmarks is a snapshot of the table of
[bgp.tools](https://bgp.tools), used with their permission, the same as in the tests and
benchmarks of bart.

The rework of this suite in December 2026, test data, probes, measuring modes and the code
generator, was developed with Claude, the AI assistant by
[Anthropic](https://www.anthropic.com); the design decisions and the review are mine.
