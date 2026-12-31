package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

type vec2 struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
}

type vec3 struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
	Z float32 `json:"z"`
}

type location struct {
	t                           *table
	r, c                        int
	path, field, raw, cell, key string
	query                       bool
	typ                         *dtype
}

func (l location) err(cat, code, msg string) {
	if l.query {
		panic(M{"category": "cli", "code": "error.cli.invalid_query_value", "table": l.t.business, "field": l.field, "option": l.path, "value": l.raw, "expectedType": l.typ.kind, "message": msg})
	}
	r, c := l.r, l.c
	if l.t.s.vertical {
		r, c = c, r
	}
	e := l.t.s.source()
	e["file"] = l.t.s.abs
	suffix := strings.TrimPrefix(l.path, l.t.record)
	if cat == "data" {
		if code == "duplicate_key" {
			l.path = l.t.business + suffix
		} else if l.field != "" {
			l.path = "{" + l.t.record + "}" + suffix
			if suffix != "."+l.field {
				e["elementValue"] = l.raw
			}
			l.raw = l.cell
		}
	}
	if cat == "validation" {
		l.path = l.t.business
		if key := l.t.field(l.t.key); key != nil && l.t.mode == "map" {
			l.path += "[" + l.key + "]"
		}
		l.path += suffix
	}

	e["row"] = r + 1
	e["column"] = c + 1
	if l.path != "" {
		e["fieldPath"] = l.path
	}
	if l.field != "" {
		e["field"] = l.field
	}
	e["value"] = l.raw
	e["category"] = cat
	e["code"] = "error." + cat + "." + code
	if cat == "validation" {
		e["code"] = "error.validator." + map[string]string{"ref": "ref.not_found", "range": "range.out_of_range", "size": "size.mismatch", "regex": "regex.mismatch", "set": "set.not_in_set", "not-default": "not_default"}[code]
	}
	e["message"] = msg
	if code == "ref" {
		e["target"] = msg
		e["message"] = fmt.Sprintf("%s = %s not found in %s", l.path, l.raw, msg)
	}
	if l.typ != nil {
		l.typ.explain(e, code)
	} else if code == "invalid_row_marker" {
		e["hint"] = "Leave column A empty for data rows, or prefix with # for comment rows"
	}
	panic(e)
}

func (d *dtype) referenceExists(value string) bool {
	// A broken target index cannot prove that a reference is missing.
	if d.target.invalidIndex {
		return true
	}
	if d.refIndex == "" {
		return d.target.keys[d.target.key+"="+value]
	}
	return d.target.keys[d.refIndex+"="+value]
}

// Only references depend on rows that may not have been read yet.
type refCheck struct {
	loc   location
	value string
}

func keyText(v any) string {
	switch x := v.(type) {
	case int64:
		return strconv.FormatInt(x, 10)
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float32:
		if x == 0 {
			return "0"
		}
	case float64:
		if x == 0 {
			return "0"
		}
	}
	return fmt.Sprint(v)
}
func isDefault(v any) bool {
	if items, ok := v.([]any); ok {
		return len(items) == 0
	}
	return v == int64(0) || v == float64(0) || v == float32(0) || v == false || v == "" || v == vec2{} || v == vec3{}
}
func (p *project) verify(d *dtype, l location, v any) {
	if v == nil {
		return
	}
	if d.target != nil {
		p.checks = append(p.checks, refCheck{l, keyText(v)})
	}
	for _, k := range d.validators {
		a := d.attrs[k]
		ok := true
		switch k {
		case "range":
			switch n := v.(type) {
			case int64:
				ok = d.bounds.contains(float64(n))
			case float64:
				ok = d.bounds.contains(n)
			case float32:
				// Preserve decimal boundary semantics for float32.
				x, _ := strconv.ParseFloat(strconv.FormatFloat(float64(n), 'g', -1, 32), 64)
				ok = d.bounds.contains(x)
			}
		case "size":
			ok = d.bounds.contains(float64(len(v.([]any))))
		case "not-default":
			ok = !isDefault(v)
		case "set":
			ok = d.allowed[v]
		case "regex":
			ok = d.pattern.MatchString(v.(string))
		}
		if !ok {
			if a, yes := v.([]any); yes {
				var parts []string
				for _, item := range a {
					parts = append(parts, fmt.Sprint(item))
				}
				l.raw = "[" + strings.Join(parts, ",") + "]"
			}
			l.err("validation", k, fmt.Sprintf("%s: %s failed %s=%s", l.path, v, k, a))
		}
	}
}
func (p *project) read(d *dtype, l location) any {
	l.typ = d
	s := l.raw
	if d.kind != "string" {
		s = strings.TrimSpace(s)
	}
	if d.nullable && (s == "" || s == "null") {
		return nil
	}
	var v any
	var err error
	if len(d.args) > 0 {
		sep := d.sep()
		a := []any{}
		var parts []string
		if s != "" {
			parts = strings.Split(s, sep)
		}
		seen := map[string]bool{}
		for _, part := range parts {
			if strings.TrimSpace(part) == "" {
				l.path += fmt.Sprintf("[%d]", len(a))
				l.raw = part
				l.err("data", "empty_element", "Empty container element")
			}
			if d.kind == "map" {
				kRaw, vRaw, ok := strings.Cut(part, "=")
				if !ok || strings.TrimSpace(kRaw) == "" || strings.TrimSpace(vRaw) == "" {
					l.path += fmt.Sprintf("[%d]", len(a))
					l.raw = part
					l.err("data", "map", "Expected non-empty key=value")
				}
				subK := l
				subK.raw = strings.TrimSpace(kRaw)
				subK.path += fmt.Sprintf("[%d].key", len(a))
				subV := l
				subV.raw = strings.TrimSpace(vRaw)
				subV.path += fmt.Sprintf("[%d].value", len(a))
				kv := []any{p.read(d.args[0], subK), p.read(d.args[1], subV)}
				key := keyText(kv[0])
				if seen[key] {
					subK.err("data", "parse_failed", "Duplicate key "+key)
				}
				seen[key] = true
				a = append(a, kv)
			} else {
				sub := l
				sub.raw = strings.TrimSpace(part)
				sub.path += "[" + strconv.Itoa(len(a)) + "]"
				item := p.read(d.args[0], sub)
				if d.kind == "set" {
					key := keyText(item)
					if seen[key] {
						sub.err("data", "parse_failed", "Duplicate key "+key)
					}
					seen[key] = true
				}
				a = append(a, item)
			}
		}
		v = a
	} else {
		if s == "" && d.kind != "string" && d.kind != "bool" && d.kind != "vec2" && d.kind != "vec3" {
			s = "0"
		}
		switch d.kind {
		case "string":
			if s == "null" {
				l.err("data", "parse_failed", "Non-nullable string")
			}
			v = s
		case "bool":
			switch strings.ToLower(s) {
			case "true":
				v = true
			case "", "false":
				v = false
			default:
				err = fmt.Errorf("invalid bool %q", s)
			}
		case "int", "long":
			bits := 32
			if d.kind == "long" {
				bits = 64
			}
			var n int64
			n, err = strconv.ParseInt(s, 10, bits)
			if n > 1<<53-1 || n < -(1<<53-1) {
				l.err("data", "parse_failed", "long outside safe integer range")
			}
			v = n
		case "float", "double":
			var x float64
			x, err = strconv.ParseFloat(s, 64)
			if math.IsNaN(x) || math.IsInf(x, 0) || d.kind == "float" && math.IsInf(float64(float32(x)), 0) {
				l.err("data", "number", "Non-finite value")
			}
			if d.kind == "float" {
				v = float32(x)
			} else {
				v = x
			}
		case "datetime":
			v, err = unixSeconds(s)
		case "vec2", "vec3":
			dim := 2
			if d.kind == "vec3" {
				dim = 3
			}
			var vals [3]float32
			if s != "" {
				sep := d.sep()
				parts := strings.Split(s, sep)
				if len(parts) != dim {
					l.err("data", "parse_failed", fmt.Sprintf("Expected %d components for %s", dim, d.kind))
				}
				for i, part := range parts {
					x, e := strconv.ParseFloat(strings.TrimSpace(part), 64)
					if e != nil {
						err = e
						break
					}
					if math.IsNaN(x) || math.IsInf(x, 0) || math.IsInf(float64(float32(x)), 0) {
						l.err("data", "number", "Non-finite value")
					}
					vals[i] = float32(x)
				}
			}
			if dim == 2 {
				v = vec2{vals[0], vals[1]}
			} else {
				v = vec3{vals[0], vals[1], vals[2]}
			}
		}
	}
	if err != nil {
		l.err("data", "parse_failed", err.Error())
	}
	if len(d.validators) > 0 {
		// A constraint failure should not hide other invalid elements in this cell.
		p.capture(func() { p.verify(d, l, v) })
	} else if d.target != nil {
		p.verify(d, l, v)
	}
	return v
}

func cellValue(row []string, col int) string {
	if col >= len(row) {
		return ""
	}
	return row[col]
}
func checkWidth(file string, row []string, r, width int) {
	for c := width; c < len(row); c++ {
		if row[c] != "" {
			panic(M{"category": "data", "code": "error.data.extra_column", "file": file, "row": r + 1, "column": c + 1, "expected": width, "value": row[c], "message": "Data beyond CSV header width", "hint": "Check for an unquoted comma or a missing header."})
		}
	}
}
func (p *project) checkRef(test refCheck) {
	if !test.loc.typ.referenceExists(test.value) {
		p.capture(func() { test.loc.err("validation", "ref", test.loc.typ.target.business) })
	}
}

// Load dependencies first. Only references within a cycle need to wait
// for the rest of the project before their keys can be checked.
func (p *project) validationOrder(needed map[*table]bool) []*table {
	seen := map[*table]bool{}
	order := make([]*table, 0, len(p.tables))
	var visit func(*table)
	visit = func(t *table) {
		if seen[t] || needed != nil && !needed[t] {
			return
		}
		seen[t] = true
		for _, name := range t.deps {
			visit(p.byName[name])
		}
		order = append(order, t)
	}
	for _, t := range p.tables {
		visit(t)
	}
	return order
}
func (p *project) validate(needed map[*table]bool) int {
	books := map[string]*openBook{}
	defer func() {
		for _, ob := range books {
			ob.close()
		}
	}()
	count := 0
	for _, t := range p.validationOrder(needed) {
		s := t.s
		width := len(s.rows[s.varRow])
		var gaps []int
		if s.name == "" {
			for i := 1; i < width; i++ {
				if s.cell(s.varRow, i) == "" {
					gaps = append(gaps, i)
				}
			}
		}
		m := make([]any, width)
		write := p.opt["bin"] != nil && p.active(t.groups)
		if write {
			t.bin.Write(make([]byte, 5))
		}
		key := t.field(t.key)
		s.records(books, func(r int, row []string) {
			marker := at(row, 0)
			if strings.HasPrefix(marker, "#") {
				return
			}
			if s.name == "" && !s.vertical && len(row) > width {
				p.capture(func() { checkWidth(s.file, row, r, width) })
			}
			if !slices.ContainsFunc(row[:min(len(row), width)], func(v string) bool { return v != "" }) {
				return
			}
			for _, i := range gaps {
				if value := cellValue(row, i); value != "" {
					p.capture(func() {
						location{t: t, r: r, c: i, raw: value}.err("data", "missing_header", "Value in unnamed column")
					})
				}
			}
			if marker != "" {
				p.capture(func() {
					location{t: t, r: r, c: 0, path: t.business, raw: marker}.err("data", "invalid_row_marker", "Leave column A empty or start with #")
				})
				return
			}
			clear(m)
			start := len(p.checks)
			idText := ""
			if key != nil {
				idText = at(row, key.col)
			}
			loc := func(f *field) location {
				v := cellValue(row, f.col)
				return location{t: t, r: r, c: f.col, path: f.path, field: f.name, raw: v, cell: v, key: idText, typ: f.typ}
			}
			for _, f := range t.fields {
				if needed != nil && !p.active(f.groups) {
					continue
				}
				before := len(p.checks)
				l := loc(f)
				if !p.capture(func() { m[f.col] = p.read(f.typ, l) }) {
					p.checks = p.checks[:before]
					if t.mode == "one" {
						t.invalidIndex = true
					}
				}
			}
			t.count++
			for _, idx := range t.indexes {
				id, ok := idx.key(m)
				if !ok {
					t.invalidIndex = true
					continue
				}
				if t.keys[id] {
					f := idx.fields[0]
					p.capture(func() {
						loc(f).err("data", "duplicate_key", "Duplicate key "+id)
					})
				}
				t.keys[id] = true
			}
			if len(p.issues) == 0 {
				if write {
					for _, f := range t.fields {
						if p.active(f.groups) {
							p.binary(&t.bin, f.typ, m[f.col])
						}
					}
				}
				if p.visit != nil {
					p.visit(t, m, t.count, p.checks[start:])
				}
			}
			pending := p.checks[:start]
			for _, test := range p.checks[start:] {
				if test.loc.typ.target.complete {
					p.checkRef(test)
				} else {
					pending = append(pending, test)
				}
			}
			p.checks = pending
			count++
		})
		t.complete = true
		if t.mode == "one" && t.count != 1 {
			t.invalidIndex = true
			p.capture(func() { coded("data", "error.data.singleton_count", t.name+" table mode=one, but size != 1") })
		}
	}
	for _, test := range p.checks {
		p.checkRef(test)
	}
	if len(p.issues) > 0 {
		panic(M{"version": 1, "ok": false, "exitCode": 1, "errors": p.issues, "tables": len(p.tables), "records": count})
	}
	return count
}

func (idx tableIndex) key(row []any) (string, bool) {
	if len(idx.fields) == 1 {
		value := row[idx.fields[0].col]
		return idx.name + "=" + keyText(value), value != nil
	}
	values := make([]any, len(idx.fields))
	for i, f := range idx.fields {
		v := row[f.col]
		if v == nil {
			return "", false
		}
		if (f.typ.kind == "float" || f.typ.kind == "double") && isDefault(v) {
			v = 0
		}
		values[i] = v
	}
	return idx.name + "=" + string(encode(values)), true
}
