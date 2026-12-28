# iprbench

Benchmarks of IP routing table implementations in Go, on the full Internet table. In short,
the fastest one for each purpose:

| | with updates | immutable |
|---|---|---|
| longest prefix match, with value | `bart.Table` | `bart.Frozen` |
| only whether an address is contained | `bart.Lite` | `netipz` |

An immutable table never changes, a new one takes its place: after a batch of updates, not
after each one. With `bart` the updates go into a `bart.Table` or `bart.Lite`, one by one or
together in a `Txn`, then `Freeze` makes the immutable copy, 20 to 50 ms for the full table.

`bart.Table` has `Contains` too, as fast as `bart.Lite`, which needs less memory. The numbers
are in the [results](#results); for small tables look at the [memory](#memory) too.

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
| `bart.Table` | 19.4 | 37.5 | 25.1 | 85.0 | 39.1 | 59.4 | 44.8 | 98.8 |
| `bart.Frozen` | **6.9** | **10.6** | **8.3** | **31.2** | **21.6** | **26.1** | **22.2** | **49.8** |
| `cidr.Table` | 78.0 | 114.4 | 66.9 | 135.7 | 100.2 | 127.3 | 80.4 | 128.5 |
| `netipds` | 108.8 | 361.2 | 152.9 | 342.0 | 115.7 | 200.9 | 127.7 | 198.2 |
| `critbitgo` | 276.4 | 983.7 | 413.9 | 1026.5 | 297.7 | 691.3 | 365.8 | 812.6 |
| `kentik/patricia` | 269.4 | 860.0 | 338.2 | 917.2 | 241.4 | 458.1 | 266.7 | 450.1 |

### `Contains`

`Contains` on the full table, ns per lookup, matching probes:

| | IPv4 warm | IPv4 cold | IPv4 zipf | IPv6 warm | IPv6 cold | IPv6 zipf |
|---|---:|---:|---:|---:|---:|---:|
| `bart.Table` | 14.3 | 19.1 | 15.8 | 27.7 | 37.3 | 31.6 |
| `bart.Lite` | 14.5 | 18.9 | 15.8 | 27.6 | 36.5 | 31.8 |
| `bart.Frozen` | 6.4 | 7.6 | 6.4 | 21.2 | 23.1 | 20.0 |
| `bart.LiteFrozen` | 4.1 | 4.2 | 3.8 | 16.2 | 17.2 | 17.7 |
| `netipz` | **3.6** | **3.5** | **3.2** | **12.9** | **13.4** | **13.6** |
| `cidr.Set` | 59.3 | 63.6 | 43.1 | 54.8 | 66.9 | 46.7 |
| `netipds` | 88.1 | 208.2 | 103.9 | 73.5 | 107.1 | 77.2 |
| `critbitgo` | 263.9 | 957.0 | 346.6 | 244.8 | 628.1 | 308.8 |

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
| `bart.Table` | 19.1 | 18.9 | 19.0 | 37.3 | 37.2 | 37.1 |
| `bart.Lite` | 18.9 | 19.0 | 18.9 | 36.5 | 37.1 | 37.0 |
| `bart.Frozen` | 7.6 | 7.7 | 7.8 | 23.1 | 22.8 | 23.3 |
| `bart.LiteFrozen` | 4.2 | 4.1 | 4.1 | 17.2 | 17.7 | 17.3 |
| `netipz` | **3.5** | **3.4** | **3.4** | **13.4** | **13.2** | **13.5** |
| `cidr.Set` | 63.6 | 62.2 | 62.8 | 66.9 | 70.0 | 67.2 |
| `netipds` | 208.2 | 203.8 | 198.2 | 107.1 | 109.3 | 108.7 |
| `critbitgo` | 957.0 | 912.0 | 966.7 | 628.1 | 621.2 | 588.5 |

No, for none of the implementations. For `netipz` this has a limit: it answers the full
table from bitmaps of the /24s and /48s and keeps the longer prefixes apart, as long as they
are not too many. With more than about 12k of these internal routes per IP version it
searches in its ranges instead, for the whole table. v0.3.0 did so with 10k already, a match
took 3.7 times as long for IPv4 then and 1.8 times for IPv6.

**Addresses inside of the internal routes**, in the same tables:

| | IPv4, with 1k | with 10k | IPv6, with 1k | with 10k |
|---|---:|---:|---:|---:|
| `bart.Table` | 13.0 | 15.6 | 18.4 | 21.1 |
| `bart.Lite` | 12.9 | 15.7 | 18.4 | 21.2 |
| `bart.Frozen` | **8.5** | 10.4 | 16.0 | 18.0 |
| `bart.LiteFrozen` | 8.8 | 10.3 | 16.0 | 17.0 |
| `netipz` | 11.4 | **7.6** | **12.6** | **11.1** |
| `cidr.Set` | 41.7 | 54.0 | 45.8 | 65.3 |
| `netipds` | 50.0 | 76.0 | 50.4 | 83.6 |
| `critbitgo` | 98.9 | 163.1 | 106.3 | 146.8 |

`bart.LiteFrozen` gains little over `bart.Frozen` here, for IPv4 they are about equally fast:
most of these addresses end at a single route longer than /24, and there both take the same
steps.

### memory

Bytes per route, 1M routes, and the Tier1Like sets of 10k and 100k routes:

| | Tier1 | Tier1Like | Uniform | Tier1Like 10k | Tier1Like 100k |
|---|---:|---:|---:|---:|---:|
| `bart.Table` | 30.5 | 38.2 | 40.5 | 72.5 | 75.0 |
| `bart.Lite` | 25.6 | 32.7 | 34.0 | 65.0 | 68.9 |
| `bart.Frozen` | 12.7 | 21.0 | 27.1 | 150.4 | 54.0 |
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
| `bart.Table` | 156 | 126 | 161 |
| `bart.Lite` | 130 | **112** | **138** |
| `bart.Frozen` | 191 | | |
| `bart.LiteFrozen` | 130 | | |
| `netipz` | **65** | | |
| `cidr.Table` | 645 | | |
| `cidr.Set` | 329 | | |
| `netipds` | 791 | 583 | 311 |
| `critbitgo` | 1177 | 600 | 397 |
| `kentik/patricia` | 738 | 1028 | 394 |

The delete and insert of `netipds` go to its `PrefixMapBuilder`, without making a new
immutable `PrefixMap`.

### what only `bart` has

On the full table, time and memory per update:

| | IPv4 | IPv6 |
|---|---:|---:|
| persistent insert, in a chain of 1000 | 5.4 µs, 10.0 KiB | 2.9 µs, 4.9 KiB |
| the same 1000 inserts in one transaction | 1.5 µs, 2.3 KiB | 0.6 µs, 0.71 KiB |

| lookups through an atomic pointer, 4 CPUs, ns per lookup | IPv4 | IPv6 |
|---|---:|---:|
| no writer | 10.8 | 15.5 |
| a writer with 10,000 persistent updates per second | 11.9 | 15.6 |
| a writer at full speed | 34.7 | 31.1 |
| updates per second at full speed | about 144,000 | about 176,000 |

`Freeze` of the full table takes 40 ns per route for a `bart.Table`, 14 ns for a
`bart.Lite`.

### in short

With the caveat of one machine:

- **`bart.Frozen` vs. `cidr.Table`, both immutable:** `Lookup` for IPv4 4 to 11 times
  faster, for IPv6 2.6 to 4.9 times, the gap is smallest in chase; 12.7 instead of 18.7
  bytes per route on Tier1, built in less than a third of the time. `cidr.Table` is a
  binary search over sorted ranges, 20 dependent steps on the full table.
- **`bart.LiteFrozen` vs. `netipz`, both immutable:** `netipz` is the fastest of all. On the
  full table a match takes 14 to 17% less time for IPv4, 0.6 to 0.7 ns, and 20 to 23% less
  for IPv6, an IPv4 miss 17 to 20% less; only an IPv6 miss takes 21 to 23% longer, half a
  nanosecond. Both need 3.5 bytes per route on Tier1; for small tables `netipz` needs much
  less, and it is built in half the time. With 1k and 10k internal routes it stays like
  that. In the internal routes themselves `netipz` is faster too, except for IPv4 with 1k of
  them. The bitmaps of `netipz` need a table with few prefixes longer than /24 and /48,
  `bart.LiteFrozen` does not depend on it.
- **`bart.LiteFrozen` vs. `cidr.Set`, both immutable:** `Contains` for IPv4 11 to 15 times
  faster, about 4 ns in every mode, for IPv6 2.6 to 3.9 times, built in less than half the
  time. Both need 3.5 bytes per route on Tier1; for small tables `cidr.Set` needs much less.
- **`netipz` vs. `cidr.Set`, both immutable:** `Contains` for IPv4 13 to 18 times faster,
  for IPv6 3.4 to 5 times; built in a fifth of the time.
- **`bart.Table` vs. the others:** `Lookup` for IPv4 4 to 10 times faster than `netipds` and
  11 to 26 times faster than `critbitgo` and `kentik/patricia`; for IPv6 2 to 3.4 times
  faster than `netipds`.
- **`bart.Frozen` vs. `bart.Table`:** `Lookup` for IPv4 2.7 to 3.5 times faster, for IPv6
  1.8 to 2.3 times, most in cold.
- **cold vs. chase:** `bart` overlaps its few cache misses, chase takes 1.7 to 3 times as
  long as cold; for `netipds`, `critbitgo` and `kentik/patricia`, long chains of dependent
  loads, the two are nearly the same.
- **parallel:** the lookups of all implementations scale with the 4 CPUs.

## how it is measured

Measured on 2026-12-28, everything in one run of `make -B`, only `netipz` in a second one,
its v0.4.0 came out in between; AMD EPYC 9275F with 4 vCPUs (L2 2 MiB per core, L3 64 MiB),
go1.26.0, `GOAMD64=v4`. Versions: `bart` v0.32.2, `netipz` v0.4.0, `netstar-labs/cidr`
v0.1.9, `netipds` v0.1.11, `critbitgo` v1.4.0, `kentik/patricia` v1.2.2. Medians of 10 runs
for the lookups, of 6 for the rest; `make` gives the confidence intervals.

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
