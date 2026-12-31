package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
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
	t                *table
	r, c             int
	path, field, raw string
	typ              *dtype
}

func (l location) err(cat, code, msg string) {
	r, c := l.r, l.c
	if l.t.s.vertical {
		r, c = c, r
	}
	e := l.t.s.source()
	e["file"] = l.t.s.abs
	suffix := strings.TrimPrefix(l.path, l.t.record)
	if cat == "data" {
		if code == "duplicate_key" {
			l.path = l.t.name + suffix
		} else if l.field != "" {
			l.path = "{" + l.t.record + "}" + suffix
			if suffix != "."+l.field {
				e["elementValue"] = l.raw
			}
			l.raw = l.t.s.cell(l.r, l.c)
		}
	}
	if cat == "validation" {
		l.path = l.t.name
		if key := l.t.field(l.t.key); key != nil && l.t.mode == "map" {
			l.path += "[" + l.t.s.cell(l.r, key.col) + "]"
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
func lookupKey(t *table, arg string) string {
	if arg == "-0" {
		if f := t.field(t.key); f != nil && (f.typ.kind == "float" || f.typ.kind == "double") {
			return "0"
		}
	}
	return arg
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
	if d.target != nil && !(strings.HasSuffix(d.attrs["ref"], "?") && isDefault(v)) {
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
			parts = strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(sep, r) })
		}
		seen := map[string]bool{}
		for _, part := range parts {
			if d.kind == "map" {
				pos := strings.IndexAny(part, d.keySeparators())
				if pos < 0 {
					l.path += fmt.Sprintf("[%d]", len(a))
					l.raw = part
					l.err("data", "map", "Expected map key separator: "+d.keySeparators())
				}
				_, size := utf8.DecodeRuneInString(part[pos:])
				kRaw, vRaw := part[:pos], part[pos+size:]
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
				if d.attrs["sep"] == "" && !strings.Contains(s, sep) {
					sep = ":"
				}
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

// Cells to the right of the field header can contain spreadsheet totals.
func (s *sheet) emptyRecord(r int) bool {
	row := s.rows[r]
	for _, v := range row[:min(len(row), len(s.rows[s.varRow]))] {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}
func (s *sheet) skipRecord(r int) bool {
	return strings.HasPrefix(s.cell(r, 0), "#") || s.emptyRecord(r)
}

func checkWidth(file string, row []string, r, width int) {
	for c := width; c < len(row); c++ {
		if row[c] != "" {
			panic(M{"category": "data", "code": "error.data.extra_column", "file": file, "row": r + 1, "column": c + 1, "expected": width, "value": row[c], "message": "Data beyond CSV header width", "hint": "Check for an unquoted comma or a missing header."})
		}
	}
}
func (p *project) validate(needed map[*table]bool) int {
	books := map[string]*openBook{}
	defer func() {
		for _, ob := range books {
			ob.close()
		}
	}()
	count := 0
	for _, t := range p.tables {
		if needed != nil && !needed[t] {
			continue
		}
		s := t.s
		s.loadRows(books)
		rowCount := 0
		var m M
		retain := p.opt["dataTarget"] != nil && p.active(t.groups)
		for r := s.start; r < len(s.rows); r++ {
			if s.name == "" && !s.vertical && len(s.rows[r]) > len(s.rows[s.varRow]) && !strings.HasPrefix(s.cell(r, 0), "#") {
				p.capture(func() { checkWidth(s.file, s.rows[r], r, len(s.rows[s.varRow])) })
			}
			if s.skipRecord(r) {
				continue
			}
			if marker := s.cell(r, 0); marker != "" {
				p.capture(func() {
					location{t: t, r: r, c: 0, path: t.name, raw: marker}.err("data", "invalid_row_marker", "Column A of a data row must be empty or start with #")
				})
				continue
			}
			if m == nil {
				m = make(M, len(t.fields))
			} else {
				clear(m)
			}
			for _, f := range t.fields {
				if needed != nil && !p.active(f.groups) {
					continue
				}
				before := len(p.checks)
				l := location{t, r, f.col, f.path, f.name, s.value(r, f.col), f.typ}
				if !p.capture(func() { m[f.name] = p.read(f.typ, l) }) {
					p.checks = p.checks[:before]
					if t.mode == "one" {
						t.invalidIndex = true
					}
				}
			}
			rowCount++
			for _, idx := range t.indexes {
				id, ok := idx.key(m)
				if !ok {
					t.invalidIndex = true
					continue
				}
				if t.keys[id] {
					f := idx.fields[0]
					p.capture(func() {
						location{t, r, f.col, f.path, f.name, s.value(r, f.col), f.typ}.err("data", "duplicate_key", "Duplicate key "+id)
					})
				}
				t.keys[id] = true
			}
			if retain || p.keep != nil && p.keep(t, m) {
				t.rows = append(t.rows, m)
				m = nil
			}
			count++
		}
		if t.mode == "one" && rowCount != 1 {
			t.invalidIndex = true
			p.capture(func() { coded("data", "error.data.singleton_count", t.name+" table mode=one, but size != 1") })
		}
	}
	for _, test := range p.checks {
		if !test.loc.typ.referenceExists(test.value) {
			p.capture(func() { test.loc.err("validation", "ref", test.loc.typ.target.name) })
		}
	}
	if len(p.issues) > 0 {
		panic(M{"version": 1, "ok": false, "exitCode": 1, "errors": p.issues, "tables": len(p.tables), "records": count})
	}
	return count
}

func (idx tableIndex) key(row M) (string, bool) {
	if len(idx.fields) == 1 {
		value, ok := row[idx.name]
		return idx.name + "=" + keyText(value), ok
	}
	values := make([]any, len(idx.fields))
	for i, f := range idx.fields {
		v, ok := row[f.name]
		if !ok {
			return "", false
		}
		if (f.typ.kind == "float" || f.typ.kind == "double") && isDefault(v) {
			v = 0
		}
		values[i] = v
	}
	return idx.name + "=" + string(encode(values)), true
}
