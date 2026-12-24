package main

import (
	"fmt"
	"math"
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
	if !strings.Contains(raw, ",") {
		n := number(raw)
		return &interval{low: n, high: n}
	}
	if len(raw) < 3 || !strings.ContainsAny(raw[:1], "[(") || !strings.ContainsAny(raw[len(raw)-1:], "])") {
		invalid()
	}
	a, b, ok := strings.Cut(raw[1:len(raw)-1], ",")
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
	unsupported := func(k string) {
		coded("validation", "error.validator."+k+".unsupported_type", fmt.Sprintf("%s does not support %s", k, d.kind))
	}
	integer := d.kind == "int" || d.kind == "long" || d.kind == "byte" || d.kind == "short"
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
		for _, s := range strings.Split(raw, ",") {
			switch {
			case d.kind == "string":
				d.allowed[s] = true
			case integer:
				n, e := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
				if e != nil {
					panic(M{"category": "runtime", "message": e.Error()})
				}
				d.allowed[n] = true
			case d.e != nil:
				var flags int64
				for _, part := range strings.Split(s, "|") {
					if strings.Contains(s, "|") {
						part = strings.TrimSpace(part)
					}
					n, found := d.e.values[part]
					if !found {
						var err error
						n, err = strconv.ParseInt(strings.TrimSpace(part), 10, 32)
						if err != nil {
							coded("schema", "error.def.enum.invalid_name", "Invalid enum name "+part)
						}
						if !d.e.flags && !d.e.ids[n] {
							coded("schema", "error.def.enum.invalid_int_value", "Invalid enum value "+part)
						}
					}
					flags |= n
				}
				d.allowed[flags] = true
			default:
				unsupported("set")
			}
		}
	}
}
