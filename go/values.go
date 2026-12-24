package main

import (
	"fmt"
	"github.com/dlclark/regexp2"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

type dtype struct {
	alternatives []*dtype
	pattern      *regexp2.Regexp
	allowed      map[any]bool
	bounds       *interval
	refIndex     string
	kind         string
	nullable     bool
	attrs        map[string]string
	args         []*dtype
	b            *bean
	e            *enum
	target       *table
}

func (p *project) parseType(raw, space string) *dtype {
	var next func() *dtype
	next = func() *dtype {
		var token string
		if strings.HasPrefix(raw, "(") {
			end := strings.Index(raw, ")")
			if end < 0 {
				schemaErr("Unclosed type %s", raw)
			}
			token = raw[1:end]
			raw = strings.TrimPrefix(raw[end+1:], ",")
		} else {
			token = raw
			first, rest, ok := strings.Cut(raw, ",")
			raw = ""
			switch strings.Split(first, "#")[0] {
			case "list", "array", "map", "set":
				if ok {
					token = first
					raw = rest
				}
			}
		}
		name, _, _ := strings.Cut(strings.TrimSpace(token), "#")
		d := &dtype{attrs: tags(token), nullable: strings.HasSuffix(name, "?")}
		if strings.HasSuffix(name, "!") {
			d.attrs["not-default"] = "1"
		}
		d.kind = strings.TrimRight(name, "?!")
		switch d.kind {
		case "bool", "byte", "short", "int", "long", "float", "double", "string", "datetime":
		case "map", "array", "list", "set":
			if d.kind == "map" {
				key, rest, ok := strings.Cut(raw, ",")
				if !ok {
					schemaErr("Invalid map %s", token)
				}
				d.args = append(d.args, p.parseType(key, space))
				raw = rest
			}
			d.args = append(d.args, next())
			for _, a := range d.args {
				if a.nullable {
					schemaErr("Nullable container element")
				}
			}
		default:
			for _, n := range []string{join(space, d.kind), d.kind} {
				if b := p.beans[n]; b != nil {
					d.b = b
					break
				}
				if e := p.enums[n]; e != nil {
					d.e = e
					break
				}
			}
			if d.b == nil && d.e == nil {
				coded("schema", "error.def.field.invalid_type", "Unknown type "+name)
			}
		}
		if target, ok := d.attrs["ref"]; ok {
			for _, spec := range strings.Split(strings.Trim(target, "{}()"), ",") {
				spec = strings.TrimSpace(spec)
				name := strings.TrimSuffix(spec, "?")
				ref := &dtype{kind: d.kind, attrs: map[string]string{"ref": spec}}
				if index, n, ok := strings.Cut(name, "@"); ok {
					ref.refIndex = index
					name = n
				}
				for _, t := range p.tables {
					if t.name == name || t.name == join(space, name) {
						ref.target = t
						break
					}
				}
				if ref.target == nil {
					coded("validation", "error.validator.ref.missing", "Reference table not found: "+name)
				}
				d.alternatives = append(d.alternatives, ref)
			}
			if len(d.alternatives) == 1 {
				d.target = d.alternatives[0].target
				d.refIndex = d.alternatives[0].refIndex
				d.alternatives = nil
			}

		}
		return d
	}
	return next()
}
func (p *project) dependencies(t *table, b *bean, seen map[string]bool) {
	if seen[b.name] {
		return
	}
	seen[b.name] = true
	var visit func(*dtype)
	visit = func(d *dtype) {
		for _, ref := range d.alternatives {
			visit(ref)
		}
		if d.target != nil {
			if p.active(t.groups) && !p.active(d.target.groups) {
				coded("validation", "error.validator.ref.not_exported", d.target.name+" is not exported")
			}
			t.deps = unique(t.deps, d.target.name)
		}
		if d.b != nil {
			p.dependencies(t, d.b, seen)
		}
		for _, arg := range d.args {
			visit(arg)
		}
	}
	for _, f := range b.fields {
		if p.active(f.groups) {
			visit(f.typ)
		}
	}
	for _, c := range p.beans {
		if c.parent == b.name {
			p.dependencies(t, c, seen)
		}
	}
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
	suffix := strings.TrimPrefix(l.path, l.t.b.name)
	if cat == "data" {
		if code == "duplicate_key" {
			l.path = l.t.name + suffix
		} else {
			l.path = "{" + l.t.b.name + "}." + l.field
			l.raw = l.t.s.cell(l.r, l.c)
		}
	}
	if cat == "validation" {
		l.path = l.t.name
		if key := l.t.b.field(l.t.key); key != nil && l.t.mode == "map" {
			l.path += "[" + l.t.s.cell(l.r, key.col) + "]"
		}
		l.path += suffix
	}

	e["row"] = r + 1
	e["column"] = c + 1
	e["fieldPath"] = l.path
	e["field"] = l.field
	e["value"] = l.raw
	e["category"] = cat
	e["code"] = "error." + cat + "." + code
	if cat == "validation" {
		e["code"] = "error.validator." + map[string]string{"ref": "ref.not_found", "range": "range.out_of_range", "size": "size.mismatch", "regex": "regex.mismatch", "set": "set.not_in_set", "not-default": "not_default", "path": "path.not_found", "index": "index.duplicate"}[code]
	}
	e["message"] = msg
	if code == "ref" {
		e["target"] = msg
		e["message"] = fmt.Sprintf("%s = %s not found in %s", l.path, l.raw, msg)
	}
	l.typ.explain(e, code)
	panic(e)
}

func (d *dtype) referenceExists(value string) bool {
	// A broken target index cannot prove that a reference is missing.
	if d.target.invalidIndex {
		return true
	}
	if d.refIndex == "" {
		return d.target.keys[d.target.key+"="+value] != 0
	}
	if d.target.mode == "one" {
		for _, row := range d.target.rows {
			if pairs, ok := row[d.refIndex].([]any); ok {
				for _, v := range pairs {
					if pair, ok := v.([]any); ok && fmt.Sprint(pair[0]) == value {
						return true
					}
				}
			}
		}
		return false
	}
	return d.target.keys[d.refIndex+"="+value] != 0
}
func (p *project) verify(d *dtype, l location, v any) {
	if v != nil && len(d.attrs) > 0 {
		l.typ = d
		p.checks = append(p.checks, func() { p.validateValue(d, l, v) })
	}
}
func isDefault(v any) bool {
	return v == int64(0) || v == float64(0) || v == float32(0) || v == false || v == ""
}
func (p *project) validateValue(d *dtype, l location, v any) {
	if v == nil {
		return
	}
	value := fmt.Sprint(v)
	zero := isDefault(v)
	for _, k := range slices.Sorted(maps.Keys(d.attrs)) {
		a := d.attrs[k]
		ok := true
		switch k {
		case "ref":
			if len(d.alternatives) > 0 {
				if !slices.ContainsFunc(d.alternatives, func(ref *dtype) bool {
					return zero && strings.HasSuffix(ref.attrs["ref"], "?") || ref.referenceExists(value)
				}) {
					l.err("validation", "ref", d.alternatives[0].target.name)
				}
			} else if !zero || !strings.HasSuffix(a, "?") {
				if !d.referenceExists(value) {
					l.err("validation", "ref", d.target.name)
				}
			}
		case "range":
			n, e := strconv.ParseFloat(value, 64)
			ok = e == nil && d.bounds.contains(n)
		case "size":
			ok = d.bounds.contains(float64(len(v.([]any))))
		case "not-default":
			ok = !zero
		case "set":
			ok = d.allowed[v]
			if !ok && d.e != nil {
				for _, item := range d.e.items {
					if item["value"] == v {
						l.raw = fmt.Sprintf("%s(%v)", item["name"], v)
						break
					}
				}
			}
		case "regex":
			var err error
			ok, err = d.pattern.MatchRunes(utf16Runes(value))
			if err != nil {
				l.err("validation", k, err.Error())
			}
		case "index":
			seen := map[string]bool{}
			for _, item := range v.([]any) {
				obj, is := item.(M)
				if !is || obj[a] == nil {
					schemaErr("Unknown index %s", a)
				}
				key := fmt.Sprint(obj[a])
				if seen[key] {
					ok = false
				}
				seen[key] = true
			}
		case "path":
			root := p.extra["pathValidator.rootDir"]
			kind, pattern, _ := strings.Cut(a, ";")
			if root == "" || strings.HasSuffix(kind, "?") && value == "" {
				continue
			}
			file := strings.TrimPrefix(value, "res://")
			if pattern != "" {
				file = strings.ReplaceAll(pattern, "*", value)
			}
			_, e := os.Stat(filepath.Join(root, file))
			ok = e == nil
		}
		if !ok {
			if a, yes := v.([]any); yes {
				var parts []string
				for _, item := range a {
					parts = append(parts, fmt.Sprint(item))
				}
				l.raw = "[" + strings.Join(parts, ",") + "," + "]"
			}
			l.err("validation", k, fmt.Sprintf("%s: %s failed %s=%s", l.path, value, k, a))
		}
	}
}
func (p *project) read(d *dtype, l location) any {
	l.typ = d
	if strings.Count(l.path, ".") > 128 {
		l.err("data", "parse_failed", "Recursive bean exceeds maximum depth")
	}
	s := l.raw
	if d.kind != "string" {
		s = strings.TrimSpace(s)
	}
	if d.nullable && ((s == "" && (d.b != nil || d.kind == "string")) || s == "null") {
		return nil
	}
	var v any
	var err error
	switch {
	case len(d.args) > 0:
		sep := d.attrs["sep"]
		a := []any{}
		var parts []string
		if s != "" {
			if sep == "" {
				parts = []string{s}
			} else {
				parts = strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(sep, r) })
			}
		}
		if len(parts)%len(d.args) != 0 {
			l.err("data", "map", "Missing map value")
		}
		seen := map[string]bool{}
		for i := 0; i < len(parts); i += len(d.args) {
			var pair []any
			for j, child := range d.args {
				sub := l
				sub.raw = strings.TrimSpace(parts[i+j])
				sub.path += fmt.Sprintf("[%d]", len(a))
				pair = append(pair, p.read(child, sub))
			}
			if d.kind == "map" || d.kind == "set" {
				key := fmt.Sprint(pair[0])
				if seen[key] {
					l.err("data", "parse_failed", "Duplicate key "+key)
				}
				seen[key] = true
			}
			if len(pair) == 1 {
				a = append(a, pair[0])
			} else {
				a = append(a, pair)
			}
		}
		v = a
	case d.b != nil:
		sep := d.b.sep
		if sep == "" {
			sep = ","
		}
		parts := strings.Split(s, sep)
		b := d.b
		m := M{}
		if b.abstract {
			b = p.beans[join(ns(b.name), parts[0])]
			if !p.concreteSubtype(b, d.b) {
				l.err("data", "parse_failed", "Invalid subtype "+parts[0])
			}
			m["$type"] = b.name
			parts = parts[1:]
		}
		if len(parts) > len(b.fields) {
			l.err("data", "bean", "Too many fields for "+b.name)
		}
		for i, f := range b.fields {
			if p.action != "" && !p.active(f.groups) {
				continue
			}
			sub := l
			sub.path += "." + f.name
			sub.raw = at(parts, i)
			m[f.name] = p.read(f.typ, sub)
		}
		v = m
	case d.e != nil:
		var n int64
		sep := d.attrs["sep"]
		if sep == "" {
			sep = "|"
		}
		for _, x := range strings.Split(s, sep) {
			x = strings.TrimSpace(x)
			i, ok := d.e.values[x]
			if !ok && x != "" {
				i, err = strconv.ParseInt(x, 10, 32)
				if err != nil {
					break
				}
				if !d.e.flags && !d.e.ids[i] {
					l.err("data", "parse_failed", "Invalid enum value "+x)
				}
			}
			n |= i
		}
		v = n
	default:
		if s == "" && d.kind != "string" {
			s = "0"
		}
		switch d.kind {
		case "string":
			if s == "null" {
				l.err("data", "parse_failed", "Non-nullable string")
			}
			if s == "\"\"" {
				s = ""
			}
			v = s
		case "bool":
			switch strings.ToLower(s) {
			case "true", "1", "y", "yes":
				v = true
			case "false", "0", "n", "no":
				v = false
			default:
				err = fmt.Errorf("invalid bool %q", s)
			}
		case "byte", "short", "int", "long":
			bits := map[string]int{"byte": 8, "short": 16, "int": 32, "long": 64}[d.kind]
			var n int64
			if bits == 32 && strings.HasPrefix(strings.ToLower(s), "0x") || bits == 8 {
				base := 10
				if bits == 32 && strings.HasPrefix(strings.ToLower(s), "0x") {
					base = 16
					s = s[2:]
				}
				var x uint64
				x, err = strconv.ParseUint(s, base, bits)
				n = int64(x)
				if bits > 8 {
					n = n << (64 - bits) >> (64 - bits)
				}
			} else {
				n, err = strconv.ParseInt(s, 10, bits)
			}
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

		}
	}
	if err != nil {
		l.err("data", "parse_failed", err.Error())
	}
	p.verify(d, l, v)
	return v
}
func (p *project) column(t *table, f *field, r, end int) any {
	s := t.s
	l := location{t, r, f.col, t.b.name + "." + f.name, f.name, s.value(r, f.col), f.typ}
	if f.typ.kind == "map" && f.end > f.col && !f.multi {
		keys := -1
		for i := s.varRow + 1; i < s.start; i++ {
			if s.cell(i, 0) == "##var" {
				keys = i
				break
			}
		}
		if keys < 0 {
			schemaErr("Missing map keys for %s", f.name)
		}
		pairs := []any{}
		seen := map[string]bool{}
		for j := f.col; j <= f.end; j++ {
			sub := l
			sub.c = j
			sub.r = keys
			sub.raw = s.cell(keys, j)
			if sub.raw == "" {
				sub.err("data", "map", "Missing map key")
			}
			key := p.read(f.typ.args[0], sub)
			id := fmt.Sprint(key)
			if seen[id] {
				sub.err("data", "parse_failed", "Duplicate key "+id)
			}
			seen[id] = true
			sub.r = r
			sub.raw = s.value(r, j)
			if sub.raw == "" {
				continue
			}
			sub.path += "[" + id + "]"
			pairs = append(pairs, []any{key, p.read(f.typ.args[1], sub)})
		}
		p.verify(f.typ, l, pairs)
		return pairs
	}
	if f.end == f.col && !f.multi {
		return p.read(f.typ, l)
	}
	d := f.typ
	if f.multi {
		if len(d.args) != 1 {
			schemaErr("Expected list %s", f.name)
		}
		d = d.args[0]
	}
	a := []any{}
	for i := r; i < end; i++ {
		sub := l
		sub.r = i
		sub.raw = s.value(i, f.col)
		if f.multi {
			empty := true
			for j := f.col; j <= f.end; j++ {
				if s.cell(i, j) != "" {
					empty = false
					break
				}
			}
			if empty {
				continue
			}
			sub.path += fmt.Sprintf("[%d]", len(a))
		}
		if d.b == nil {
			a = append(a, p.read(d, sub))
			continue
		}
		m := M{}
		for j := f.col; j <= f.end; j++ {
			key := s.cell(s.start-1, j)
			field := d.b.field(key)
			if field == nil {
				schemaErr("Unknown field %s.%s", d.b.name, key)
			}
			if p.action != "" && !p.active(field.groups) {
				continue
			}
			x := sub
			x.c = j
			x.raw = s.value(i, j)
			x.path += "." + key
			m[key] = p.read(field.typ, x)
		}
		a = append(a, m)
	}
	if !f.multi {
		return a[0]
	}
	p.verify(f.typ, l, a)
	return a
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
func (p *project) validate(needed map[*table]bool) int {
	count := 0
	for _, main := range p.tables {
		if needed != nil && !needed[main] {
			continue
		}
		for _, s := range main.inputs {
			s.loadRows()
			copyTable := *main
			copyTable.s = s
			t := &copyTable
			multi := false
			for _, f := range t.b.fields {
				multi = multi || f.multi
			}
			for r := s.start; r < len(s.rows); {
				end := r + 1
				if multi {
					for end < len(s.rows) && s.cell(end, 1) == "" && s.cell(end, 0) == "" && !s.emptyRecord(end) {
						end++
					}
				}
				tag := s.cell(r, 0)
				if strings.HasPrefix(tag, "##") || s.emptyRecord(r) || tag != "" && (len(p.opt["includeTag"]) > 0 && !slices.Contains(p.opt["includeTag"], tag) || slices.Contains(p.opt["excludeTag"], tag)) {
					r = end
					continue
				}
				m := M{}
				for _, f := range t.b.fields {
					if needed != nil && !p.active(f.groups) {
						continue
					}
					before := len(p.checks)
					if !p.capture(func() { m[f.name] = p.column(t, f, r, end) }) {
						p.checks = p.checks[:before]
						if main.mode == "one" {
							main.invalidIndex = true
						}
					}
				}
				for _, index := range split(t.key) {
					var values []any
					keys := strings.Split(index, "+")
					for _, k := range keys {
						v, ok := m[k]
						if !ok {
							main.invalidIndex = true
							break
						}
						values = append(values, v)
					}
					if len(values) != len(keys) {
						continue
					}
					var id string
					if len(values) == 1 {
						id = index + "=" + fmt.Sprint(values[0])
					} else {
						id = index + "=" + string(encode(values))
					}
					if t.keys[id] != 0 {
						f := t.b.field(keys[0])
						p.capture(func() {
							location{t, r, f.col, t.b.name + "." + f.name, f.name, s.value(r, f.col), f.typ}.err("data", "duplicate_key", "Duplicate key "+id)
						})
					}
					t.keys[id] = len(main.rows) + 1
				}
				main.rows = append(main.rows, m)
				count++
				r = end
			}
		}
		t := main
		if t.mode == "one" && len(t.rows) != 1 {
			main.invalidIndex = true
			p.capture(func() { coded("data", "error.data.singleton_count", t.name+" table mode=one, but size != 1") })
		}
	}
	for _, test := range p.checks {
		p.capture(test)
	}
	if len(p.issues) > 0 {
		panic(M{"version": 1, "ok": false, "exitCode": 1, "errors": p.issues, "tables": len(p.tables), "records": count})
	}
	return count
}

func utf16Runes(text string) []rune {
	units := make([]rune, 0, len(text))
	for _, r := range text {
		if r > 0xffff {
			hi, lo := utf16.EncodeRune(r)
			units = append(units, hi, lo)
		} else {
			units = append(units, r)
		}
	}
	return units
}

func compilePattern(s string) *regexp2.Regexp {
	// .NET regex operates on UTF-16 code units, including in literal patterns.
	var pattern strings.Builder
	for _, r := range s {
		if r > 0xffff {
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(&pattern, "\\u%04x\\u%04x", hi, lo)
		} else {
			pattern.WriteRune(r)
		}
	}
	re, e := regexp2.Compile(pattern.String(), regexp2.None)
	if e != nil {
		coded("schema", "error.def.field.invalid_type", fmt.Sprintf("Invalid regular expression %s: %s", s, e))
	}
	re.MatchTimeout = 2 * time.Second
	return re
}

func (d *dtype) checkDefinition() {
	d.compileValidators()
	for _, ref := range d.alternatives {
		ref.checkDefinition()
	}
	invalid := func(code, detail string) { coded("validation", "error.validator."+code, detail) }
	if t := d.target; t != nil {
		key := d.refIndex
		switch t.mode {
		case "map":
			if key != "" {
				invalid("ref.map_no_sub_index", t.name)
			}
			key = t.key
		case "list":
			if key == "" {
				invalid("ref.list_need_index", t.name)
			}
			if !slices.Contains(split(t.key), key) {
				invalid("ref.list_invalid_index", t.name+"."+key)
			}
		case "one":
			if key == "" {
				invalid("ref.singleton_index", t.name)
			}
		}
		f := t.b.field(key)
		if f == nil {
			invalid("ref.index_missing", t.name+"."+key)
		}
		keyType := f.typ
		code := "ref.type_mismatch_" + t.mode + "_key"
		if t.mode == "one" {
			if keyType.kind != "map" {
				invalid("ref.index_not_map", key)
			}
			keyType = keyType.args[0]
			code = "ref.type_mismatch_map_index"
		}
		if d.kind != keyType.kind {
			invalid(code, d.kind+" cannot reference "+t.name+"."+key)
		}
	}
	if key := d.attrs["index"]; key != "" {
		if len(d.args) != 1 {
			invalid("index.unsupported_type", d.kind)
		}
		b := d.args[0].b
		if b == nil {
			invalid("index.not_bean", d.kind)
		}
		if b.field(key) == nil {
			invalid("index.not_exist", b.name+"."+key)
		}
	}
	for _, child := range d.args {
		child.checkDefinition()
	}
}
