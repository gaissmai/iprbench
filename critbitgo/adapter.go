package main_test

import (
	"net"

	"local/iprbench/common"

	"github.com/k-sone/critbitgo"
)

// adapter
type Table struct {
	v4 *critbitgo.Net
	v6 *critbitgo.Net
}

func NewTable() *Table {
	return &Table{
		v4: critbitgo.NewNet(),
		v6: critbitgo.NewNet(),
	}
}

func (t *Table) Insert(pfx net.IPNet, val any) {
	if common.IPis4(pfx.IP) {
		if err := t.v4.Add(&pfx, val); err != nil {
			panic(err)
		}
		return
	}
	if err := t.v6.Add(&pfx, val); err != nil {
		panic(err)
	}
}

func (t *Table) Delete(pfx net.IPNet) {
	if common.IPis4(pfx.IP) {
		if _, _, err := t.v4.Delete(&pfx); err != nil {
			panic(err)
		}
		return
	}
	if _, _, err := t.v6.Delete(&pfx); err != nil {
		panic(err)
	}
}

// Lookup returns the value of the longest matching route. critbitgo stores
// values as interface{}.
func (t *Table) Lookup(ip net.IP) (val any, ok bool) {
	var route *net.IPNet
	if common.IPis4(ip) {
		route, val, _ = t.v4.MatchIP(ip)
	} else {
		route, val, _ = t.v6.MatchIP(ip)
	}
	return val, route != nil
}

func (t *Table) Contains(ip net.IP) bool {
	if common.IPis4(ip) {
		ok, _ := t.v4.ContainedIP(ip)
		return ok
	}

	ok, _ := t.v6.ContainedIP(ip)
	return ok
}
