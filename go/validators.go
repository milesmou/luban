package main

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
)

type interval struct {
	low, high         float64
	openLow, openHigh bool
}

func (b *interval) contains(x float64) bool {
	return (x > b.low || !b.openLow && x == b.low) && (x < b.high || !b.openHigh && x == b.high)
}

func parseInterval(raw string, integer bool) *interval {
	invalid := func() { coded("validation", "error.validator.range.invalid", "Invalid range "+raw) }
	number := func(s string) float64 {
		if integer {
			n, e := strconv.ParseInt(s, 10, 64)
			if e != nil {
				invalid()
			}
			return float64(n)
		}
		n, e := strconv.ParseFloat(s, 64)
		if e != nil {
			invalid()
		}
		return n
	}
	if !strings.Contains(raw, "..") {
		n := number(raw)
		return &interval{low: n, high: n}
	}
	if len(raw) < 4 || !strings.ContainsAny(raw[:1], "[(") || !strings.ContainsAny(raw[len(raw)-1:], "])") {
		invalid()
	}
	a, b, ok := strings.Cut(raw[1:len(raw)-1], "..")
	if !ok {
		invalid()
	}
	r := &interval{math.Inf(-1), math.Inf(1), raw[0] == '(', raw[len(raw)-1] == ')'}
	if a = strings.TrimSpace(a); a != "" {
		r.low = number(a)
	}
	if b = strings.TrimSpace(b); b != "" {
		r.high = number(b)
	}
	return r
}

func (d *dtype) compileValidators() {
	for _, k := range slices.Sorted(maps.Keys(d.attrs)) {
		switch k {
		case "sep", "ref", "kvsep":
		case "range", "size", "set", "regex", "not-default":
			d.validators = append(d.validators, k)
		default:
			coded("validation", "error.validator.unknown", "Unknown type attribute "+k)
		}
	}
	unsupported := func(k string) {
		coded("validation", "error.validator."+k+".unsupported_type", fmt.Sprintf("%s does not support %s", k, d.kind))
	}
	integer := d.kind == "int" || d.kind == "long"
	if pattern, ok := d.attrs["regex"]; ok {
		if d.kind != "string" {
			unsupported("regex")
		}
		d.pattern = compilePattern(pattern)
	}
	if raw, ok := d.attrs["range"]; ok {
		if !integer && d.kind != "float" && d.kind != "double" {
			unsupported("range")
		}
		d.bounds = parseInterval(raw, integer)
	}
	if raw, ok := d.attrs["size"]; ok {
		if len(d.args) == 0 {
			unsupported("size")
		}
		d.bounds = parseInterval(raw, true)
	}
	if raw, ok := d.attrs["set"]; ok {
		d.allowed = map[any]bool{}
		for _, s := range strings.Split(raw, "|") {
			switch {
			case d.kind == "string":
				d.allowed[s] = true
			case integer:
				n, e := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
				if e != nil {
					coded("validation", "error.validator.set.invalid", "Invalid set value "+s)
				}
				d.allowed[n] = true
			default:
				unsupported("set")
			}
		}
	}
}
