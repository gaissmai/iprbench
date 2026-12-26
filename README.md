# iprbench

Benchmarks of IP routing table implementations in Go, on the full Internet table:

| | structure | `Lookup`, longest match with value | `Contains`, any match | updates |
|---|---|---|---|---|
| [`bart.Table`](https://github.com/gaissmai/bart) | multibit trie | `Lookup` | `Contains` | yes, also persistent and in transactions |
| `bart.Lite` | the same trie, without values | | `Contains` | yes |
| `bart.Frozen` | immutable flat copy of a `bart.Table`, by `Freeze` | `Lookup` | `Contains` | no |
| `bart.LiteFrozen` | immutable flat copy of a `bart.Lite`, by `Freeze` | | `Contains` | no |
| [`netipds`](https://github.com/aromatt/netipds) | binary radix trie, the immutable `PrefixMap` | `ParentOf` | `Encompasses` | on the `PrefixMapBuilder` |
| [`cidr.Table`](https://github.com/netstar-labs/cidr) | disjoint sorted ranges, binary search | `Lookup` | | no, made by a builder |
| `cidr.Set` | merged sorted ranges, binary search | | `Contains` | no, made by a builder |
| [`netipz.IPSet`](https://github.com/oschwald/netipz) | merged sorted range boundaries, jump table over the top bits or bitmap of the /24s | | `Contains` | no, made by a builder |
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
| `bart.Table` | 19.3 | 37.6 | 25.6 | 79.9 | 39.0 | 59.6 | 46.1 | 98.5 |
| `bart.Frozen` | **12.9** | **17.7** | **14.1** | **47.0** | **27.3** | **34.6** | **28.3** | **63.4** |
| `cidr.Table` | 78.9 | 113.2 | 67.5 | 136.1 | 98.2 | 129.4 | 81.2 | 129.2 |
| `netipds` | 107.0 | 361.8 | 147.9 | 364.7 | 115.8 | 207.3 | 129.3 | 195.9 |
| `kentik/patricia` | 277.7 | 926.0 | 370.3 | 941.2 | 231.6 | 465.1 | 260.5 | 503.8 |
| `critbitgo` | 277.6 | 1004.1 | 396.2 | 1006.9 | 297.6 | 677.0 | 360.1 | 825.1 |

### `Contains`

`Contains` on the full table, ns per lookup, matching probes:

| | IPv4 warm | IPv4 cold | IPv4 zipf | IPv6 warm | IPv6 cold | IPv6 zipf |
|---|---:|---:|---:|---:|---:|---:|
| `bart.Table` | 14.4 | 18.9 | 16.1 | 27.3 | 37.0 | 32.2 |
| `bart.Lite` | 14.5 | 18.6 | 15.7 | 27.8 | 36.7 | 31.8 |
| `bart.Frozen` | 10.8 | 13.1 | 10.7 | 25.7 | 29.7 | 25.0 |
| `bart.LiteFrozen` | 8.3 | 8.1 | 8.4 | **16.3** | **17.3** | **17.9** |
| `cidr.Set` | 57.1 | 62.9 | 42.0 | 52.7 | 66.5 | 46.7 |
| `netipz` | **4.0** | **3.8** | **3.5** | 21.5 | 23.6 | 23.5 |
| `netipds` | 85.8 | 212.4 | 102.6 | 75.6 | 111.7 | 79.4 |
| `critbitgo` | 261.0 | 938.6 | 357.5 | 245.2 | 623.0 | 300.5 |

### memory

Bytes per route, 1M routes, and the Tier1Like sets of 10k and 100k routes:

| | Tier1 | Tier1Like | Uniform | Tier1Like 10k | Tier1Like 100k |
|---|---:|---:|---:|---:|---:|
| `bart.Table` | 30.5 | 38.2 | 40.5 | 72.5 | 75.0 |
| `bart.Lite` | 25.6 | 32.7 | 34.0 | 65.0 | 68.9 |
| `bart.Frozen` | 14.5 | 21.3 | 27.5 | 152.4 | 56.0 |
| `bart.LiteFrozen` | **3.5** | 9.2 | 2.3 | 86.9 | 33.6 |
| `cidr.Table` | 18.7 | 23.8 | 21.9 | 25.4 | 25.3 |
| `cidr.Set` | **3.5** | **7.9** | **1.9** | **13.1** | **12.0** |
| `netipz` | 6.1 | 12.7 | 2.2 | 19.8 | 20.4 |
| `netipds` | 65.9 | 64.7 | 53.9 | 70.2 | 69.0 |
| `critbitgo` | 115.4 | 115.5 | 115.5 | 115.3 | 115.4 |
| `kentik/patricia` | 132.7 | 132.7 | 132.7 | 122.2 | 165.9 |

`bart.LiteFrozen`, `cidr.Set` and `netipz` don't store the routes, only what they cover:
far less than the routes on Tier1, and least for the overlapping Uniform set. `netipz` adds
jump tables, or the bitmap, to the ranges of `cidr.Set` and builds them as needed, so it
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
| `bart.Table` | 161 | 130 | 162 |
| `bart.Lite` | **127** | **110** | **147** |
| `bart.Frozen` | 176 | | |
| `bart.LiteFrozen` | 134 | | |
| `cidr.Table` | 634 | | |
| `cidr.Set` | 326 | | |
| `netipz` | 152 | | |
| `netipds` | 828 | 568 | 309 |
| `critbitgo` | 1259 | 623 | 400 |
| `kentik/patricia` | 766 | 1048 | 400 |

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
| no writer | 9.7 | 15.3 |
| a writer with 10,000 persistent updates per second | 11.1 | 15.5 |
| a writer at full speed | 37.6 | 28.6 |
| updates per second at full speed | about 146,000 | about 174,000 |

`Freeze` of the full table takes 32 ns per route for a `bart.Table`, 29 ns for a
`bart.Lite`.

### in short

With the caveat of one machine:

- **`bart.Frozen` vs. `cidr.Table`, both immutable:** `Lookup` for IPv4 3 to 6 times
  faster, for IPv6 2 to 3.7 times, the gap is smallest in chase; 14.5 instead of 18.7
  bytes per route on Tier1, built in less than a third of the time. `cidr.Table` is a
  binary search over sorted ranges, 20 dependent steps on the full table.
- **`bart.LiteFrozen` vs. `cidr.Set`, both immutable:** `Contains` for IPv4 5 to 8 times
  faster, about 8 ns in every mode, for IPv6 2.6 to 3.8 times, built in less than half the
  time. Both need 3.5 bytes per route on Tier1, the least of all; for small tables
  `cidr.Set` needs much less.
- **`bart.LiteFrozen` vs. `netipz`, both immutable:** on the full table `netipz` is the
  fastest for IPv4, a match takes less than half the time of `bart.LiteFrozen`, a miss 16 to
  26% less. For an IPv6 match `netipz` takes 31 to 37% longer, an IPv6 miss is the same.
  `bart.LiteFrozen` needs less memory on Tier1, 3.5 instead of 6.1 bytes per route,
  `netipz` much less for small tables. The IPv4 lookups of `netipz` on Tier1 go through a
  bitmap with a bit per /24. It is used only for large, dense sets whose range boundaries
  all fall on /24s, as in the Internet table; a single longer prefix outside the other
  routes, e.g. an internal /32, turns it off for the whole set. That case is not measured
  here.
- **`netipz` vs. `cidr.Set`, both immutable:** `Contains` for IPv4 12 to 17 times faster,
  for IPv6 2 to 3 times; built in less than half the time.
- **`bart.Table` vs. the others:** for IPv4 5 to 10 times faster than `netipds` and 12 to
  27 times faster than `kentik/patricia` and `critbitgo`; for IPv6 2 to 3.5 times faster than
  `netipds`.
- **`bart.Frozen` vs. `bart.Table`:** about a third faster warm, 36 to 53% out of the
  caches: zipf, cold and chase.
- **cold vs. chase:** `bart` overlaps its few cache misses, chase is about twice as slow as
  cold; for `netipds`, `kentik/patricia` and `critbitgo`, long chains of dependent loads, the
  two are about the same.
- **parallel:** the lookups of all implementations scale with the 4 CPUs.

## how it is measured

Measured on 2026-12-16, AMD EPYC 9275F with 4 vCPUs (L2 2 MiB per core, L3 64 MiB),
go1.26.0, `GOAMD64=v4`, iprbench 9644992, the lookups on d485c09 with warm in a random
order, `bart.Frozen` again on 2026-12-17 on 7c55973 with `bart` v0.31.2, bart-only on
2026-12-24 with `bart` v0.31.4, `bart.LiteFrozen` and `netipz` on 2026-12-26 with `bart`
7cf336b, the code of v0.32.0. `bart.Table`, measured again with them, was within 5% of the
numbers above. Since v0.31.0 only the frozen tables and the copy of a node, for persistent
updates and transactions, have changed. Versions: `bart` as given, v0.31.0 for the rest,
`netipds` v0.1.11, `netstar-labs/cidr` v0.1.9, `netipz` v0.2.0, `critbitgo` v1.4.0,
`kentik/patricia` v1.2.2. Medians of 10 runs for the lookups, of 6 for the rest; `make
all` gives the confidence intervals.

### test data

The **Tier1** prefix test records, 1,079,475 IPv4 and 263,049 IPv6 routes, are a snapshot
of the full Internet routing table of [bgp.tools](https://bgp.tools), used with their
permission, see [testdata](testdata/README.md). It is the same table as in the tests and
benchmarks of `bart`.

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
Tier1Like sets, up to 100k prefixes, warm only:

| mode | probes | the lookups | what it shows |
|---|---|---|---|
| warm | 1Ki, the next one drawn at random | independent | the tries in the caches |
| cold | 1Mi, spread over the whole table | independent, the CPU overlaps their cache misses | the throughput |
| zipf | 1Mi, drawn from those of cold with a Zipf distribution, s = 1.1 | independent | real traffic: the top 100 destinations get about half of the lookups, the top 1000 about 70% |
| chase | the 1Mi of cold, the next index depends on the value found | each waits for the previous one | the latency |

chase runs only for `Lookup` and only for matching probes: `Contains` and a miss have no
value to depend on, and a dependency on the found/not-found result breaks, the CPU predicts
it.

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
large IPv4 set whose boundaries all fall on /24s, as on Tier1, through a bitmap instead.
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
benchmarks of `bart`.

The rework of this suite in December 2026, test data, probes, measuring modes and the code
generator, was developed with Claude, the AI assistant by
[Anthropic](https://www.anthropic.com); the design decisions and the review are mine.
