// Command gen writes the benchmarks and tests of all implementations from
// one set of templates, run it from the root of the repository:
//
//	go run ./gen
//
// The implementations differ only in the few expressions of their lib
// entry below. The generated code calls the methods directly: no
// interfaces, no function values and no generics in the measurement,
// all three would add an indirect call of a few nanoseconds and prevent
// inlining.
package main

import (
	"bytes"
	"fmt"
	"go/format"
	"log"
	"os"
	"path/filepath"
	"strings"
	"text/template"
)

// lib describes how to use one implementation. Expressions use rt for the
// table or builder, route and i in the insert loop, PROBE for a probe.
type lib struct {
	Dir    string
	Import string // import path of the implementation, "" if only its adapter uses it
	Note   string // comment above newTable

	Type        string // the table under test
	Empty       string // a new, empty table or builder
	RouteConv   string // converts the []netip.Prefix for Insert and Delete, "" for none
	RouteType   string // element type after RouteConv, netip.Prefix by default
	RouteImport string // import for RouteType, "" for none
	Insert      string // inserts route with value uint32(i)
	UsesIndex   bool   // Insert uses i
	Finish      string // the table under test, made from rt
	Delete      string // deletes route

	ProbeConv string // converts the []netip.Addr probes, "" for none
	ProbeOne  string // converts one probe ip for the correctness test

	Contains string // reports whether a route matches PROBE, "" if there is no such lookup
	Lookup   string // sets val and ok for PROBE, "" if there is no such lookup
	ValType  string
	ValDep   string // int made from val, 0 at runtime, for the chase mode
	ValWrong string // reports whether val is not the index wantIdx

	CorrectImports []string

	Immutable bool // no updates: no update_test.go
}

// files returns the names of the generated files of l.
func (l lib) files() []string {
	if l.Immutable {
		return fileNames[:len(fileNames)-1]
	}
	return fileNames
}

var libs = []lib{
	{
		Dir:    "bart",
		Import: "github.com/gaissmai/bart",
		Type:   "*bart.Table[uint32]", Empty: "new(bart.Table[uint32])",
		Insert: "rt.Insert(route, uint32(i))", UsesIndex: true, Finish: "rt",
		Delete:   "rt.Delete(route)",
		ProbeOne: "ip",
		Contains: "rt.Contains(PROBE)",
		Lookup:   "val, ok = rt.Lookup(PROBE)", ValType: "uint32",
		ValDep: "int(val >> 31)", ValWrong: "int(val) != wantIdx",
	},
	{
		Dir:    "lite",
		Import: "github.com/gaissmai/bart",
		Note:   "Lite has no values, so there is no Lookup benchmark.",
		Type:   "*bart.Lite", Empty: "new(bart.Lite)",
		Insert: "rt.Insert(route)", Finish: "rt",
		Delete:   "rt.Delete(route)",
		ProbeOne: "ip",
		Contains: "rt.Contains(PROBE)",
	},
	{
		Dir:    "frozen",
		Import: "github.com/gaissmai/bart",
		Note: "Frozen is an immutable copy of a bart.Table, made by Freeze: no updates.\n" +
			"Not aggregated before, unlike litefrozen: only prefixes with equal values\n" +
			"merge, with a value per route nothing does. The size is measured without\n" +
			"the table it is made from.",
		Type: "*bart.Frozen[uint32]", Empty: "new(bart.Table[uint32])",
		Insert: "rt.Insert(route, uint32(i))", UsesIndex: true, Finish: "rt.Freeze()",
		ProbeOne: "ip",
		Contains: "rt.Contains(PROBE)",
		Lookup:   "val, ok = rt.Lookup(PROBE)", ValType: "uint32",
		ValDep: "int(val >> 31)", ValWrong: "int(val) != wantIdx",
		Immutable: true,
	},
	{
		Dir:    "litefrozen",
		Import: "github.com/gaissmai/bart",
		Note: "LiteFrozen is an immutable copy of a bart.Lite, made by Freeze: no\n" +
			"updates, and no values, so there is no Lookup benchmark. The Lite is\n" +
			"aggregated before, as a user of LiteFrozen would do: the fewest prefixes\n" +
			"with the same Contains. The size is measured without the Lites it is\n" +
			"made from.",
		Type: "*bart.LiteFrozen", Empty: "new(bart.Lite)",
		Insert: "rt.Insert(route)", Finish: "rt.AggregatePersist().Freeze()",
		ProbeOne:  "ip",
		Contains:  "rt.Contains(PROBE)",
		Immutable: true,
	},
	{
		Dir:    "netipds",
		Import: "github.com/aromatt/netipds",
		Note: "netipds looks up prefixes, the probes are converted to /32 and /128\n" +
			"before the measurement. Contains is PrefixMap.Encompasses, Lookup is\n" +
			"PrefixMap.ParentOf, both on the immutable PrefixMap; updates go to the\n" +
			"PrefixMapBuilder. The size is measured without the builder.",
		Type: "*netipds.PrefixMap[uint32]", Empty: "new(netipds.PrefixMapBuilder[uint32])",
		Insert: "_ = rt.Set(route, uint32(i))", UsesIndex: true, Finish: "rt.PrefixMap()",
		Delete:    "_ = rt.Remove(route)",
		ProbeConv: "common.AddrsToPfxs", ProbeOne: "netip.PrefixFrom(ip, ip.BitLen())",
		Contains: "rt.Encompasses(PROBE)",
		Lookup:   "_, val, ok = rt.ParentOf(PROBE)", ValType: "uint32",
		ValDep: "int(val >> 31)", ValWrong: "int(val) != wantIdx",
		CorrectImports: []string{"net/netip"},
	},
	{
		Dir:    "netstar-cidr",
		Import: "github.com/netstar-labs/cidr",
		Note: "cidr.Table is immutable, made by TableBuilder.Freeze: no updates. It\n" +
			"resolves the nesting into disjoint address ranges, a lookup is a binary\n" +
			"search. It has no Contains, membership is cidr.Set, see netstar-cidr-set.\n" +
			"The size is measured without the builder.",
		Type: "*cidr.Table[uint32]", Empty: "cidr.NewTableBuilder[uint32]()",
		Insert: "rt.Add(route, uint32(i))", UsesIndex: true, Finish: "rt.Freeze()",
		ProbeOne: "ip",
		Lookup:   "val, ok = rt.Lookup(PROBE)", ValType: "uint32",
		ValDep: "int(val >> 31)", ValWrong: "int(val) != wantIdx",
		Immutable: true,
	},
	{
		Dir:    "netstar-cidr-set",
		Import: "github.com/netstar-labs/cidr",
		Note: "cidr.Set is immutable, made by Builder.Freeze: no updates, and no\n" +
			"values, so there is no Lookup benchmark. It merges the routes into\n" +
			"disjoint address ranges, a lookup is a binary search. The size is\n" +
			"measured without the builder.",
		Type: "*cidr.Set", Empty: "cidr.NewBuilder()",
		Insert: "rt.Add(route)", Finish: "rt.Freeze()",
		ProbeOne:  "ip",
		Contains:  "rt.Contains(PROBE)",
		Immutable: true,
	},
	{
		Dir:    "netipz",
		Import: "github.com/oschwald/netipz",
		Note: "netipz.IPSet is immutable, made by IPSetBuilder.IPSet: no updates, and\n" +
			"no values, so there is no Lookup benchmark. It merges the routes into\n" +
			"sorted range boundaries with a jump table over the top bits. The size\n" +
			"is measured without the builder.",
		Type: "*netipz.IPSet", Empty: "new(netipz.IPSetBuilder)",
		Insert: "rt.AddPrefix(route)", Finish: "common.Must(rt.IPSet())",
		ProbeOne:  "ip",
		Contains:  "rt.Contains(PROBE)",
		Immutable: true,
	},
	{
		Dir: "critbitgo",
		Note: "critbitgo takes net.IP and net.IPNet, the probes and routes are\n" +
			"converted before the measurement. It stores values as interface{}.",
		Type: "*Table", Empty: "NewTable()",
		RouteConv: "common.PfxsToIPNets", RouteType: "net.IPNet", RouteImport: "net",
		Insert: "rt.Insert(route, uint32(i))", UsesIndex: true, Finish: "rt",
		Delete:    "rt.Delete(route)",
		ProbeConv: "common.AddrsToIPs", ProbeOne: "common.AddrToIP(ip)",
		Contains: "rt.Contains(PROBE)",
		Lookup:   "val, ok = rt.Lookup(PROBE)", ValType: "any",
		ValDep: "int(val.(uint32) >> 31)", ValWrong: "val != uint32(wantIdx)",
	},
	{
		Dir:  "kentik-patricia",
		Note: "kentik/patricia has no lookup without value, so there is no Contains\nbenchmark.",
		Type: "*Table[uint32]", Empty: "NewTable[uint32]()",
		Insert: "rt.Insert(route, uint32(i))", UsesIndex: true, Finish: "rt",
		Delete:   "rt.Delete(route)",
		ProbeOne: "ip",
		Lookup:   "val, ok = rt.Lookup(PROBE)", ValType: "uint32",
		ValDep: "int(val >> 31)", ValWrong: "int(val) != wantIdx",
	},
}

var funcs = template.FuncMap{
	// call puts the probe expression into a call
	"call": func(expr, probe string) string { return strings.ReplaceAll(expr, "PROBE", probe) },
	// conv applies a conversion function, if any
	"conv": func(fn, arg string) string {
		if fn == "" {
			return arg
		}
		return fn + "(" + arg + ")"
	},
	// comment turns lines into a Go comment
	"comment": func(s string) string {
		if s == "" {
			return ""
		}
		return "// " + strings.ReplaceAll(s, "\n", "\n// ") + "\n"
	},
}

var tmpls = template.Must(template.New("").Funcs(funcs).Parse(files))

// fileNames are the generated files in every directory, the names of the
// templates.
var fileNames = []string{"setup_test.go", "lpm_test.go", "correct_test.go", "size_test.go", "build_test.go", "parallel_test.go", "update_test.go"}

// render returns the gofmt-ed content of one generated file.
func render(l lib, name string) ([]byte, error) {
	if l.RouteType == "" {
		l.RouteType = "netip.Prefix"
	}
	var buf bytes.Buffer
	if err := tmpls.ExecuteTemplate(&buf, name, l); err != nil {
		return nil, err
	}
	src, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("%s/%s: %w\n%s", l.Dir, name, err, buf.Bytes())
	}
	return src, nil
}

func main() {
	log.SetFlags(0)
	for _, l := range libs {
		for _, name := range l.files() {
			src, err := render(l, name)
			if err != nil {
				log.Fatal(err)
			}
			if err := os.MkdirAll(l.Dir, 0o755); err != nil {
				log.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(l.Dir, name), src, 0o644); err != nil {
				log.Fatal(err)
			}
		}
	}
}
