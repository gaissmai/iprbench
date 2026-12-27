# iprbench

Benchmarks of IP routing table implementations in Go, on the full Internet table. In short,
the fastest one for each purpose:

| | with updates | immutable |
|---|---|---|
| longest prefix match, with value | `bart.Table` | `bart.Frozen` |
| only whether an address is contained | `bart.Lite` | `netipz`, or `bart.LiteFrozen` with thousands of routes longer than /24 and /48 |

An immutable table is built again for every change. `bart.Table` has `Contains` too, as fast
as `bart.Lite`, which needs less memory. The numbers are in the [results](#results); for
small tables look at the [memory](#memory) too.

The implementations:

| | structure | `Lookup`, longest match with value | `Contains`, any match | updates |
|---|---|---|---|---|
| [`bart.Table`](https://github.com/gaissmai/bart) | multibit trie | `Lookup` | `Contains` | yes, also persistent and in transactions |
| `bart.Lite` | the same trie, without values | | `Contains` | yes |
| `bart.Frozen` | immutable flat copy of a `bart.Table`, by `Freeze` | `Lookup` | `Contains` | no |
| `bart.LiteFrozen` | immutable flat copy of a `bart.Lite`, by `Freeze` | | `Contains` | no |
| [`netipz.IPSet`](https://github.com/oschwald/netipz) | merged sorted range boundaries, jump table over the top bits or bitmaps of the /24s and /48s | | `Contains` | no, made by a builder |
| [`cidr.Table`](https://github.com/netstar-labs/cidr) | disjoint sorted ranges, binary search | `Lookup` | | no, made by a builder |
| `cidr.Set` | merged sorted ranges, binary search | | `Contains` | no, made by a builder |
| [`netipds`](https://github.com/aromatt/netipds) | binary radix trie, the immutable `PrefixMap` | `ParentOf` | `Encompasses` | on the `PrefixMapBuilder` |
| [`critbitgo`](https://github.com/k-sone/critbitgo) | crit-bit tree | `MatchIP` | `ContainedIP` | yes |
| [`kentik/patricia`](https://github.com/kentik/patricia) | Patricia tree | `FindDeepestTag` | | yes |

`github.com/Asphaltt/lpmtrie` was removed: it returns wrong results. When a prefix is
inserted after a more specific one inside it, e.g. 61.0.0.0/9 after 61.105.178.0/24,
lookups find the shorter prefix only for addresses at its start, 61.124.26.168 is a miss.

## results

AMD EPYC 9275F, 4 vCPUs, go1.26.0, `GOAMD64=v4`, medians; Tier1 is the full table, the
modes warm, cold, zipf and chase are explained in [how it is measured](#how-it-is-measured).
The numbers of one machine, measure on your own.

### `Lookup`

`Lookup` with value on the full table, ns per lookup, matching probes:

| | IPv4 warm | IPv4 cold | IPv4 zipf | IPv4 chase | IPv6 warm | IPv6 cold | IPv6 zipf | IPv6 chase |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `bart.Table` | 19.2 | 39.0 | 24.4 | 81.9 | 38.5 | 59.7 | 45.7 | 96.5 |
| `bart.Frozen` | **13.0** | **18.1** | **14.2** | **47.2** | **27.4** | **34.4** | **28.5** | **62.3** |
| `cidr.Table` | 77.0 | 116.1 | 66.1 | 133.4 | 96.5 | 125.7 | 79.3 | 127.3 |
| `netipds` | 103.5 | 361.6 | 152.7 | 357.3 | 118.5 | 201.1 | 130.4 | 194.2 |
| `critbitgo` | 285.3 | 1005.0 | 406.8 | 986.9 | 302.4 | 676.1 | 370.0 | 827.3 |
| `kentik/patricia` | 264.5 | 875.9 | 349.4 | 908.7 | 236.8 | 448.3 | 265.9 | 474.4 |

### `Contains`

`Contains` on the full table, ns per lookup, matching probes:

| | IPv4 warm | IPv4 cold | IPv4 zipf | IPv6 warm | IPv6 cold | IPv6 zipf |
|---|---:|---:|---:|---:|---:|---:|
| `bart.Table` | 14.2 | 18.2 | 15.4 | 27.4 | 37.6 | 31.8 |
| `bart.Lite` | 14.4 | 18.9 | 15.7 | 27.4 | 36.6 | 30.6 |
| `bart.Frozen` | 10.8 | 12.7 | 10.3 | 25.8 | 30.0 | 25.2 |
| `bart.LiteFrozen` | 4.1 | 4.2 | 3.8 | 16.2 | 17.3 | 17.6 |
| `netipz` | **3.6** | **3.5** | **3.3** | **12.9** | **13.3** | **13.9** |
| `cidr.Set` | 58.2 | 63.2 | 42.9 | 54.9 | 66.8 | 46.6 |
| `netipds` | 82.6 | 211.2 | 106.4 | 74.3 | 109.3 | 77.5 |
| `critbitgo` | 263.9 | 963.8 | 356.2 | 249.8 | 617.1 | 303.9 |

### `Contains` with internal routes

The table of a router in a company or a university holds more than the full table: also its
own loopbacks, links and small subnets, with prefixes longer than /24 and /48. The full table
has none of these. So 1k or 10k such internal routes per IP version are added to it, see
[test data](#test-data), and two kinds of addresses are looked up in the larger table, ns per
lookup, matching probes, cold.

**Addresses on the Internet**, the same as in the table above. Do the internal routes slow
down the lookups of all the others?

| | IPv4, full table | with 1k | with 10k | IPv6, full table | with 1k | with 10k |
|---|---:|---:|---:|---:|---:|---:|
| `bart.Table` | 18.2 | 18.7 | 19.1 | 37.6 | 37.3 | 37.6 |
| `bart.Lite` | 18.9 | 18.9 | 18.5 | 36.6 | 36.4 | 36.5 |
| `bart.Frozen` | 12.7 | 12.8 | 12.9 | 30.0 | 29.3 | 29.6 |
| `bart.LiteFrozen` | 4.2 | 4.2 | **4.0** | 17.3 | 17.2 | **17.2** |
| `netipz` | **3.5** | **3.4** | 12.9 | **13.3** | **13.4** | 23.5 |
| `cidr.Set` | 63.2 | 62.6 | 65.2 | 66.8 | 67.1 | 68.7 |
| `netipds` | 211.2 | 202.9 | 211.4 | 109.3 | 109.0 | 109.3 |
| `critbitgo` | 963.8 | 971.5 | 943.8 | 617.1 | 616.9 | 585.0 |

`netipz` answers the full table from bitmaps of the /24s and /48s. They keep a small number
of longer prefixes apart, with 1k internal routes nothing changes. With 10k there are too
many and `netipz` searches in its ranges instead, for the whole table: a match takes 3.7
times as long for IPv4 and 1.8 times for IPv6. The time of the others hardly changes.

**Addresses inside of the internal routes**, in the same tables:

| | IPv4, with 1k | with 10k | IPv6, with 1k | with 10k |
|---|---:|---:|---:|---:|
| `bart.Table` | 13.0 | 15.7 | 18.4 | 21.5 |
| `bart.Lite` | 13.0 | 15.6 | 18.4 | 21.0 |
| `bart.Frozen` | 9.0 | 11.4 | 16.4 | 19.0 |
| `bart.LiteFrozen` | **8.6** | **10.2** | 15.7 | 16.8 |
| `netipz` | 10.8 | 11.0 | **13.3** | **10.4** |
| `cidr.Set` | 41.9 | 55.2 | 46.5 | 64.8 |
| `netipds` | 50.5 | 74.5 | 50.5 | 83.6 |
| `critbitgo` | 96.4 | 156.1 | 101.2 | 148.8 |

### memory

Bytes per route, 1M routes, and the Tier1Like sets of 10k and 100k routes:

| | Tier1 | Tier1Like | Uniform | Tier1Like 10k | Tier1Like 100k |
|---|---:|---:|---:|---:|---:|
| `bart.Table` | 30.5 | 38.2 | 40.5 | 72.5 | 75.0 |
| `bart.Lite` | 25.6 | 32.7 | 34.0 | 65.0 | 68.9 |
| `bart.Frozen` | 14.5 | 21.3 | 27.5 | 151.6 | 56.0 |
| `bart.LiteFrozen` | **3.5** | 9.2 | 2.3 | 86.8 | 33.6 |
| `netipz` | **3.5** | **6.6** | 2.2 | 19.8 | 20.5 |
| `cidr.Table` | 18.7 | 23.8 | 21.9 | 25.4 | 25.3 |
| `cidr.Set` | **3.5** | 7.9 | **1.9** | **13.1** | **12.0** |
| `netipds` | 65.9 | 64.7 | 53.9 | 70.2 | 69.0 |
| `critbitgo` | 115.4 | 115.5 | 115.5 | 115.3 | 115.4 |
| `kentik/patricia` | 132.7 | 132.7 | 132.7 | 122.2 | 165.9 |

`bart.LiteFrozen`, `cidr.Set` and `netipz` don't store the routes, only what they cover:
far less than the routes on Tier1, and least for the overlapping Uniform set. `netipz` adds
jump tables, or the bitmaps, to the ranges of `cidr.Set` and builds them as needed, so it
stays small for small tables too. For small tables `bart.Frozen` and `bart.LiteFrozen` may
need more memory per route than `bart.Table`: from 1,024 prefixes of an IP version on, they
hold a direct pointing over the first 16 bits, a fixed 512 KiB per IP version for
`bart.Frozen` and 256 KiB for `bart.LiteFrozen`. With 10k routes that is the larger part of
both. It makes the lookups faster at every size.

### build and update

ns per route: build of the full table, delete of all its routes, and insert of 200k
Tier1Like routes:

| | build Tier1 | delete Tier1 | insert 200k |
|---|---:|---:|---:|
| `bart.Table` | 155 | 125 | 159 |
| `bart.Lite` | 128 | **118** | **143** |
| `bart.Frozen` | 173 | | |
| `bart.LiteFrozen` | 132 | | |
| `netipz` | **65** | | |
| `cidr.Table` | 641 | | |
| `cidr.Set` | 323 | | |
| `netipds` | 804 | 557 | 309 |
| `critbitgo` | 1146 | 597 | 420 |
| `kentik/patricia` | 730 | 1034 | 398 |

The delete and insert of `netipds` go to its `PrefixMapBuilder`, without making a new
immutable `PrefixMap`.

### what only `bart` has

On the full table, time and memory per update:

| | IPv4 | IPv6 |
|---|---:|---:|
| persistent insert, in a chain of 1000 | 5.3 µs, 10.0 KiB | 2.9 µs, 4.9 KiB |
| the same 1000 inserts in one transaction | 1.5 µs, 2.3 KiB | 0.6 µs, 0.71 KiB |

| lookups through an atomic pointer, 4 CPUs, ns per lookup | IPv4 | IPv6 |
|---|---:|---:|
| no writer | 9.4 | 15.4 |
| a writer with 10,000 persistent updates per second | 10.6 | 15.8 |
| a writer at full speed | 30.4 | 27.4 |
| updates per second at full speed | about 142,000 | about 167,000 |

`Freeze` of the full table takes 32 ns per route for a `bart.Table`, 15 ns for a
`bart.Lite`.

### in short

With the caveat of one machine:

- **`bart.Frozen` vs. `cidr.Table`, both immutable:** `Lookup` for IPv4 3 to 6 times
  faster, for IPv6 2 to 3.7 times, the gap is smallest in chase; 14.5 instead of 18.7
  bytes per route on Tier1, built in less than a third of the time. `cidr.Table` is a
  binary search over sorted ranges, 20 dependent steps on the full table.
- **`bart.LiteFrozen` vs. `netipz`, both immutable:** on the full table `netipz` is the
  fastest of all. A match takes 14 to 16% less time for IPv4, about half a nanosecond, and
  20 to 23% less for IPv6, an IPv4 miss 16 to 18% less; only an IPv6 miss takes 20 to 23%
  longer. Both need 3.5 bytes per route on Tier1; for small tables `netipz` needs much
  less, and it is built in half the time. The bitmaps of `netipz` need a table with few
  prefixes longer than /24 and /48. With 10k internal routes, `bart.LiteFrozen` is 3 times
  faster for an IPv4 match, twice for an IPv4 miss and 1.3 to 1.4 times for IPv6; only
  lookups in the internal IPv6 routes themselves are faster with `netipz`.
- **`bart.LiteFrozen` vs. `cidr.Set`, both immutable:** `Contains` for IPv4 11 to 15 times
  faster, about 4 ns in every mode, for IPv6 2.6 to 3.9 times, built in less than half the
  time. Both need 3.5 bytes per route on Tier1; for small tables `cidr.Set` needs much less.
- **`netipz` vs. `cidr.Set`, both immutable:** `Contains` for IPv4 13 to 18 times faster,
  for IPv6 3.4 to 5 times; built in a fifth of the time.
- **`bart.Table` vs. the others:** `Lookup` for IPv4 4 to 9 times faster than `netipds` and
  11 to 26 times faster than `critbitgo` and `kentik/patricia`; for IPv6 2 to 3.4 times
  faster than `netipds`.
- **`bart.Frozen` vs. `bart.Table`:** `Lookup` about 30% faster warm, 35 to 53% out of the
  caches: zipf, cold and chase.
- **cold vs. chase:** `bart` overlaps its few cache misses, chase takes 1.6 to 2.6 times as
  long as cold; for `netipds`, `critbitgo` and `kentik/patricia`, long chains of dependent
  loads, the two are nearly the same.
- **parallel:** the lookups of all implementations scale with the 4 CPUs.

## how it is measured

Measured on 2026-12-27, everything in one run of `make -B`, AMD EPYC 9275F with 4 vCPUs (L2
2 MiB per core, L3 64 MiB), go1.26.0, `GOAMD64=v4`. Versions: `bart` v0.32.1, `netipz`
v0.3.0, `netstar-labs/cidr` v0.1.9, `netipds` v0.1.11, `critbitgo` v1.4.0,
`kentik/patricia` v1.2.2. Medians of 10 runs for the lookups, of 6 for the rest; `make`
gives the confidence intervals.

### test data

The **Tier1** prefix test records, 1,079,475 IPv4 and 263,049 IPv6 routes, are a snapshot
of the full Internet routing table of [bgp.tools](https://bgp.tools), used with their
permission, see [testdata](testdata/README.md). It is the same table as in the tests and
benchmarks of `bart`.

The **internal routes** are 1k or 10k random IPv4 prefixes in 10.0.0.0/8 and as many IPv6
prefixes in one /48 of unique local addresses, added to Tier1: 30% loopbacks, /32 and /128,
30% links, /30 to /31 and /127, the rest subnets, /24 to /29 and /64. Internal networks with
public addresses would not change `Contains`, the full table covers them already. Only
`Contains` is measured with them.

The **Tier1Like** test sets are random prefixes distributed like the full table: the
length is drawn with the weights of the lengths in Tier1, about 64% /24 for IPv4 and 46%
/48 for IPv6, and the first octet of IPv4 and the first 16 bits of IPv6 with the weights of
these blocks in Tier1; the rest of the address is random. The weights are computed from the
Tier1 file, they follow it on a refresh. Mixed sets hold 4 parts IPv4 to 1 part IPv6, about
the ratio in Tier1. They model the full table only partly: real prefixes cluster within the
blocks as well, which a trie with shared nodes profits from. With 1M prefixes, `bart.Table`
needs about 38 bytes per route on Tier1Like and 30 on Tier1, `netipds` 65 and 66.

The **Uniform** set, uniformly distributed lengths, /8-28 for IPv4 and /16-56 for IPv6 in
2000::/3, and addresses spread over the whole space, unlike any real table, is a
counter-check for the memory, and adds short and nested prefixes to the correctness tests.

The probe addresses are generated independently of the implementations under test: a
matching address is drawn uniformly from inside a random route, a missing address uniformly
from the address space (IPv6: 2000::/3) and checked against the coverage of the routes. All
test sets are generated with fixed seeds, so every run, and every implementation, gets the
same prefixes and probes.

### the lookups

On the full table, the lookups run in four modes, after the cache sweep of `bart`; on the
Tier1Like sets, up to 100k prefixes, warm only. With internal routes the probes are the same
as on the full table, and those in the internal routes run cold:

| mode | probes | the lookups | what it shows |
|---|---|---|---|
| warm | 1Ki, the next one drawn at random | independent | the tries in the caches |
| cold | 1Mi, spread over the whole table | independent, the CPU overlaps their cache misses | the throughput |
| zipf | 1Mi, drawn from those of cold with a Zipf distribution, s = 1.1 | independent | real traffic: the top 100 destinations get about half of the lookups, the top 1000 about 70% |
| chase | the 1Mi of cold, the next index depends on the value found | each waits for the previous one | the latency |

chase runs only for `Lookup` and only for matching probes: `Contains` and a miss have no
value to depend on, and a dependency on the found/not-found result breaks, the CPU predicts
it.

With internal routes, `miss` still means a miss of the full table, the probes stay the same.
A few of the IPv4 misses are then inside an internal route, with 10k of them at most 0.1%,
too few to show in the times.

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
all for code with many data-dependent branches. With warm in a fixed order, `cidr.Table`
looked up IPv4 in 12.7 ns and was as fast as `bart.Table`. cold, zipf and chase run through
1Mi probes in order, too many to learn. zipf mostly lies between warm and cold: the hot
paths stay in the caches, the long tail doesn't. For `cidr.Table` zipf is even faster than
warm: the hottest destinations come back often enough for the branch predictor to learn
their paths.

### the other benchmarks

| benchmark | what is measured |
|---|---|
| size | the memory per route of the tables |
| parallel | read-only lookups from GOMAXPROCS goroutines on one shared table, the probes of cold, `-cpu=1,2,4`; for others `make -B parallel CPUS=1,2,4,8` |
| build | the time per route to build the table from the full table, from empty to ready for lookups: the snapshot of `netipds`, `Freeze` of `bart.Frozen`, `bart.LiteFrozen`, `cidr.Table` and `cidr.Set` included |
| update | the time per route to insert and delete the Tier1Like sets, and to delete all routes of the full table |

What only `bart` has, in [bart-only](bart-only), on the full table:

| benchmark | what is measured |
|---|---|
| persist | a new version with one prefix more or less, `InsertPersist` and `DeletePersist`; the old version stays as it is |
| txn | batches of 1 to 1000 inserts, as a chain of persistent updates and as one transaction, the time per update |
| freeze | `Freeze` of `bart.Table` and `bart.Lite`, the time per route |
| rcu | lookups from GOMAXPROCS goroutines through an atomic pointer, without a writer, with a writer publishing up to 10,000 persistent updates per second, and with one publishing as many as it manages |

### the tables under test

All tables store a `uint32` per route, e.g. an index of a next hop; `critbitgo` stores its
values as `interface{}`. `critbitgo` takes `net.IP` and `net.IPNet`, `netipds` looks up `/32`
and `/128` prefixes: the probes are converted before the measurement.

The immutable tables, `bart.Frozen`, `bart.LiteFrozen`, `cidr.Table`, `cidr.Set` and
`netipz.IPSet`, have no update benchmarks, and their memory is measured without the table
or builder they are made from. `netipds` looks up on the immutable `PrefixMap`, its memory
is measured without the builder; its insert and delete times are those of the
`PrefixMapBuilder`, without making a new `PrefixMap`. `cidr.Table` resolves the nesting
into disjoint ranges with the value of the longest match, `cidr.Set` merges the routes
into the ranges they cover; they are in the directories `netstar-cidr` and
`netstar-cidr-set`. `netipz.IPSet` merges them the same way, keeps the boundaries of the
ranges in a sorted array and finds them through a jump table over the top bits; for a
large, dense set whose boundaries mostly fall on /24s for IPv4 or on /48s for IPv6, as on
Tier1, through bitmaps instead.
`bart.Fast` is gone, it is an alias of `bart.Table` now.

Neither the `bart.Lite` nor the `bart.Table` is aggregated with `AggregatePersist` before
`Freeze`. `bart.LiteFrozen` only has `Contains`, its `Freeze` drops the prefixes covered by
others itself. For `bart.Frozen` a prefix may only be merged with or dropped below one of
equal value, else `Lookup` would change. Here every route has a value of its own, its
index, so nothing could be aggregated. In a real table with few distinct values, e.g. next
hops, it would gain.

## make your own benchmarks

```
  $ # IMPORTANT: set the proper cpu feature flags for amd64, e.g.
  $ export GOAMD64=v3

  $ make dep
  $ make -B all   # takes some time!
```

`make` writes the results of each implementation into its directory, `lpm.bm`, `size.bm`,
`parallel.bm`, `build.bm` and `update.bm`, those of bart-only into `bart-only.bm`, and
prints one table per kind, all implementations side by side, compared with `bart.Table` in
the first column, made with
[benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat). The `.bm` files are not
part of the repository: they depend on the machine, measure on your own.

The benchmark names are key=value pairs, e.g.
`Lookup/lib=bart/data=tier1/ip=4/probe=match/mode=cold` or
`Size/lib=netipds/data=tier1like/ip=6/n=100k`:

| key | values |
|---|---|
| `lib` | the implementation, the directory |
| `data` | `tier1`, `tier1-internal`, `tier1like`, `uniform` |
| `n` | the number of routes of a `tier1like` or `uniform` set, of the internal routes per IP version for `tier1-internal` |
| `ip` | `4`, `6`, `all` |
| `probe` | `match`, `miss`, `internal` |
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
benchmarks of `bart`.

The rework of this suite in December 2026, test data, probes, measuring modes and the code
generator, was developed with Claude, the AI assistant by
[Anthropic](https://www.anthropic.com); the design decisions and the review are mine.
