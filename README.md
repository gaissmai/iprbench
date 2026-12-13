# iprbench
comparing benchmarks for some golang IP routing table implementations:

```
	github.com/gaissmai/bart.Table
	github.com/gaissmai/bart.Lite
	github.com/gaissmai/bart.Frozen
	github.com/gaissmai/bart.LiteFrozen
	github.com/aromatt/netipds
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
  bart.Lite, bart.Frozen and bart.LiteFrozen, `ContainedIP` of critbitgo, `Encompasses` of
  netipds.
- **Lookup** returns the value of the longest matching route: `Lookup` of bart.Table and
  bart.Frozen, `MatchIP` of critbitgo, `ParentOf` of netipds, `FindDeepestTag` of
  kentik/patricia.

On the full table, the lookups run in four modes, after the cache sweep of bart:

- **warm**: 1Ki probes, independent lookups; the touched nodes stay in the caches.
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

Besides:

- **size**: the memory per route of the tables.
- **parallel**: read-only lookups from GOMAXPROCS goroutines on one shared table, with the
  probes of the cold mode, run with `-cpu=1,2,4,8` (`make parallel CPUS=...` for others).
- **build**: the time per route to build the table under test from the full table, from
  empty to ready for lookups, the snapshot of netipds and the `Freeze` of bart.Frozen and
  bart.LiteFrozen included.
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

All tables store a `uint32` per route, e.g. an index of a next hop; critbitgo stores its
values as `interface{}`. netipds is measured as the immutable `PrefixMap`, its builder is
dropped before the memory is measured. critbitgo takes `net.IP` and `net.IPNet`, netipds
looks up `/32` and `/128` prefixes: the probes are converted before the measurement.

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

The benchmarks and tests of all implementations are generated from one set of templates,
[gen](gen/main.go): an implementation is described by a few expressions, how to insert,
delete and look up. The generated code calls the methods directly, no interfaces, no
function values and no generics in the measurement. After a change, run `make gen`; a test
fails if a generated file is out of date.

The results of the former measurements are removed, they were made with probes that
favored some implementations. New numbers will follow after the rework of the suite.

## Credit

The full Internet routing table used by the benchmarks is a snapshot of the table of
[bgp.tools](https://bgp.tools), used with their permission, the same as in the tests and
benchmarks of bart.

The rework of this suite in December 2026, test data, probes, measuring modes and the code
generator, was developed with Claude, the AI assistant by
[Anthropic](https://www.anthropic.com); the design decisions and the review are mine.
