# a failed go test must fail the recipe, not only the tee behind it
SHELL       := bash
.SHELLFLAGS := -e -o pipefail -c

# the implementations, each in its own directory; the immutable ones have
# no update benchmarks. CPUS are the GOMAXPROCS of the parallel benchmarks.
LIBS    := bart lite frozen litefrozen netipds netstar-cidr netstar-cidr-set critbitgo kentik-patricia
MUTABLE := bart lite netipds critbitgo kentik-patricia
CPUS    ?= 1,2,4,8

.PHONY: all dep gen size lpm parallel build update bart-only

all: size lpm parallel build update bart-only

dep:
	go mod tidy
	go install tool

# the benchmarks and tests of all implementations are generated, see gen/main.go
gen:
	go run ./gen

# one table per kind of benchmark, all implementations side by side,
# compared with bart, the first column
size: $(LIBS:%=%/size.bm)
	@go tool benchstat -ignore=pkg $^

lpm: $(LIBS:%=%/lpm.bm)
	@go tool benchstat -ignore=pkg $^

parallel: $(LIBS:%=%/parallel.bm)
	@go tool benchstat -ignore=pkg $^

build: $(LIBS:%=%/build.bm)
	@go tool benchstat -ignore=pkg $^

update: $(MUTABLE:%=%/update.bm)
	@go tool benchstat -ignore=pkg $^

# what only bart has: persistent updates, transactions, Freeze, RCU
bart-only: bart-only/bart-only.bm
	@go tool benchstat -ignore=pkg $^

# Every recipe writes to $@.tmp and renames it only when all its go test
# runs succeeded: a failed run leaves no result file behind, the .tmp stays
# to look at.

# lookups: Contains and Lookup, on the full table in the modes warm, cold
# and chase, see common.Mode
%/lpm.bm:
	go test -run=XX -count=10 -cpu=1 -bench='^Benchmark(Contains|Lookup)' -timeout=60m ./$* | tee $@.tmp
	mv $@.tmp $@

# tree/trie sizes, deterministic -> -benchtime=1x
%/size.bm:
	go test -run=XX -count=6 -cpu=1 -bench=Size -benchtime=1x -timeout=25m ./$* | tee $@.tmp
	mv $@.tmp $@

# read-only lookups from GOMAXPROCS goroutines on one table, cold probes
%/parallel.bm:
	go test -run=XX -count=6 -cpu=$(CPUS) -bench=Parallel -timeout=60m ./$* | tee $@.tmp
	mv $@.tmp $@

# build the table under test from the full table, immutable ones included
%/build.bm:
	go test -run=XX -count=6 -cpu=1 -bench=Build -timeout=25m ./$* | tee $@.tmp
	mv $@.tmp $@

# insert/delete
%/update.bm:
	go test -run=XX -count=6 -cpu=1 -bench='Insert|Delete' -timeout=25m ./$* | tee $@.tmp
	mv $@.tmp $@

# the RCU benchmark with a writer next to the readers needs several CPUs
bart-only/bart-only.bm:
	go test -run=XX -count=6 -cpu=1 -bench='Persist|Txn|Freeze' -timeout=60m ./bart-only | tee $@.tmp
	go test -run=XX -count=6 -cpu=$(CPUS) -bench=RCU -timeout=60m ./bart-only | tee -a $@.tmp
	mv $@.tmp $@
