# Test data

`prefixes.txt.gz` is the full Internet routing table of the benchmarks:
a snapshot of the table of [bgp.tools](https://bgp.tools), fetched on
2026-12-09 and used with their permission. It is the same file as in
[bart](https://github.com/gaissmai/bart) (`internal/tests/testdata`), so
the numbers here and there are measured on the same table.

It holds only the prefixes, no ASNs or other fields: those seen by at
least 1,000 collectors of bgp.tools, one prefix per line, IPv4 then IPv6,
each in numeric order. 1,079,475 IPv4 and 263,049 IPv6 prefixes. The
benchmarks read them in a fixed pseudo-random order.

To refresh it, take the file from bart, or fetch the dump with a
User-Agent that names you, as bgp.tools asks (https://bgp.tools/kb/api),
at most once:

    curl -A "iprbench test data - you@example.org" -o table.jsonl \
        https://bgp.tools/table.jsonl

and convert it, in this directory:

    python3 - table.jsonl <<'PY' | gzip -9 -n > prefixes.txt.gz
    import json, ipaddress, sys
    best = {}
    with open(sys.argv[1]) as f:
        for line in f:
            r = json.loads(line)
            best[r['CIDR']] = max(best.get(r['CIDR'], 0), r['Hits'])
    nets = [ipaddress.ip_network(k) for k, h in best.items() if h >= 1000]
    nets.sort(key=lambda n: (n.version, int(n.network_address), n.prefixlen))
    print('\n'.join(map(str, nets)))
    PY

Keep both repositories on the same file, and update the counts in
`common/common_test.go` (`TestFullTable`).
