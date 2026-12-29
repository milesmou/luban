package main

import (
	"fmt"
	"maps"
	"math"
	"regexp"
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

type dtype struct {
	pattern  *regexp.Regexp
	allowed  map[any]bool
	bounds   *interval
	refIndex string
	kind     string
	nullable bool
	attrs    map[string]string
	args     []*dtype
	target   *table
}

func (d *dtype) sep() string {
	if s := d.attrs["sep"]; s != "" {
		return s
	}
	if d.kind == "vec2" || d.kind == "vec3" {
		return ":"
	}
	return "|"
}

func (p *project) parseType(raw, space string) *dtype {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		coded("schema", "error.def.field.invalid_type", "Empty type")
	}
	lt := strings.IndexByte(raw, '<')
	hash := strings.IndexByte(raw, '#')
	var d *dtype
	if lt >= 0 && (hash < 0 || lt < hash) {
		base := strings.TrimSpace(raw[:lt])
		if base != "list" && base != "set" && base != "map" {
			coded("schema", "error.def.field.invalid_type", "Unknown container type "+base)
		}
		depth, gt := 0, -1
		escaped := false
		for i := lt; i < len(raw); i++ {
			if escaped {
				escaped = false
				continue
			}
			switch raw[i] {
			case '\\':
				escaped = true
			case '<':
				depth++
			case '>':
				depth--
				if depth == 0 {
					gt = i
				}
			}
			if gt >= 0 {
				break
			}
		}
		if gt < 0 {
			coded("schema", "error.def.field.invalid_type", "Unclosed type "+raw)
		}
		inner := strings.TrimSpace(raw[lt+1 : gt])
		if inner == "" {
			coded("schema", "error.def.field.invalid_type", "Empty container element type in "+raw)
		}
		rest := strings.TrimSpace(raw[gt+1:])
		suffix, _, _ := strings.Cut(rest, "#")
		suffix = strings.TrimSpace(suffix)
		if suffix == "?" {
			schemaErr("Nullable container is not supported: %s", raw)
		}
		if suffix != "" && suffix != "!" {
			coded("schema", "error.def.field.invalid_type", "Invalid type suffix "+raw)
		}
		d = &dtype{kind: base, attrs: tags("x" + rest)}
		if suffix == "!" {
			d.attrs["not-default"] = "1"
		}
		if base == "map" {
			colon := -1
			aDepth, bDepth := 0, 0
			esc := false
			for i := 0; i < len(inner); i++ {
				if esc {
					esc = false
					continue
				}
				switch inner[i] {
				case '\\':
					esc = true
				case '<':
					aDepth++
				case '>':
					aDepth--
				case '(', '[', '{':
					bDepth++
				case ')', ']', '}':
					bDepth--
				case ':':
					if aDepth == 0 && bDepth == 0 {
						colon = i
					}
				}
				if colon >= 0 {
					break
				}
			}
			if colon <= 0 || colon == len(inner)-1 {
				coded("schema", "error.def.field.invalid_type", "Expected map<K:V> in "+raw)
			}
			kType := p.parseType(inner[:colon], space)
			vType := p.parseType(inner[colon+1:], space)
			if len(kType.args) > 0 || kType.kind == "vec2" || kType.kind == "vec3" {
				coded("schema", "error.def.field.invalid_type", "Map key must be a scalar type in "+raw)
			}
			d.args = []*dtype{kType, vType}
		} else {
			d.args = []*dtype{p.parseType(inner, space)}
		}
		for _, a := range d.args {
			if a.nullable {
				schemaErr("Nullable container element")
			}
		}
	} else {
		name, _, _ := strings.Cut(raw, "#")
		name = strings.TrimSpace(name)
		d = &dtype{attrs: tags(raw), nullable: strings.HasSuffix(name, "?")}
		if strings.HasSuffix(name, "!") {
			d.attrs["not-default"] = "1"
		}
		d.kind = strings.TrimRight(name, "?!")
		switch d.kind {
		case "bool", "int", "long", "float", "double", "string", "datetime", "vec2", "vec3":
		default:
			coded("schema", "error.def.field.invalid_type", "Unknown type "+name)
		}
	}
	if target, ok := d.attrs["ref"]; ok {
		spec := strings.TrimSpace(strings.Trim(target, "{}()"))
		if strings.Contains(spec, ",") {
			coded("validation", "error.validator.ref.invalid", "Multiple ref targets are not supported: "+target)
		}
		name := strings.TrimSuffix(spec, "?")
		if index, n, hasIdx := strings.Cut(name, "@"); hasIdx {
			d.refIndex = index
			name = n
		}
		for _, t := range p.tables {
			if t.name == name || t.name == join(space, name) {
				d.target = t
				break
			}
		}
		if d.target == nil {
			coded("validation", "error.validator.ref.missing", "Reference table not found: "+name)
		}
	}
	return d
}
func (p *project) dependencies(t *table) {
	var visit func(*dtype)
	visit = func(d *dtype) {
		if d.target != nil {
			if p.active(t.groups) && !p.active(d.target.groups) {
				coded("validation", "error.validator.ref.not_exported", d.target.name+" is not exported")
			}
			t.deps = unique(t.deps, d.target.name)
		}
		for _, arg := range d.args {
			visit(arg)
		}
	}
	for _, f := range t.fields {
		if p.active(f.groups) {
			visit(f.typ)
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
	suffix := strings.TrimPrefix(l.path, l.t.record)
	if cat == "data" {
		if code == "duplicate_key" {
			l.path = l.t.name + suffix
		} else if l.field != "" {
			l.path = "{" + l.t.record + "}." + l.field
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
		return d.target.keys[d.target.key+"="+value] != 0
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
	return v == int64(0) || v == float64(0) || v == float32(0) || v == false || v == "" || v == vec2{} || v == vec3{}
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
			if !zero || !strings.HasSuffix(a, "?") {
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
		case "regex":
			ok = d.pattern.MatchString(value)
		}
		if !ok {
			if a, yes := v.([]any); yes {
				var parts []string
				for _, item := range a {
					parts = append(parts, fmt.Sprint(item))
				}
				l.raw = "[" + strings.Join(parts, ",") + "]"
			}
			l.err("validation", k, fmt.Sprintf("%s: %s failed %s=%s", l.path, value, k, a))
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
				kRaw, vRaw, ok := strings.Cut(part, ":")
				if !ok {
					l.err("data", "map", "Expected key:value entry in map")
				}
				subK := l
				subK.raw = strings.TrimSpace(kRaw)
				subK.path += fmt.Sprintf("[%d].key", len(a))
				subV := l
				subV.raw = strings.TrimSpace(vRaw)
				subV.path += fmt.Sprintf("[%d].value", len(a))
				kv := []any{p.read(d.args[0], subK), p.read(d.args[1], subV)}
				key := fmt.Sprint(kv[0])
				if seen[key] {
					l.err("data", "parse_failed", "Duplicate key "+key)
				}
				seen[key] = true
				a = append(a, kv)
			} else {
				sub := l
				sub.raw = strings.TrimSpace(part)
				sub.path += fmt.Sprintf("[%d]", len(a))
				item := p.read(d.args[0], sub)
				if d.kind == "set" {
					key := fmt.Sprint(item)
					if seen[key] {
						l.err("data", "parse_failed", "Duplicate key "+key)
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
	p.verify(d, l, v)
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
		for r := s.start; r < len(s.rows); r++ {
			marker := s.cell(r, 0)
			if strings.HasPrefix(marker, "#") || s.emptyRecord(r) {
				continue
			}
			if marker != "" {
				p.capture(func() {
					location{t: t, r: r, c: 0, path: t.name, raw: marker}.err("data", "invalid_row_marker", "Column A of a data row must be empty or start with #")
				})
				continue
			}
			m := M{}
			for _, f := range t.fields {
				if needed != nil && !p.active(f.groups) {
					continue
				}
				before := len(p.checks)
				l := location{t, r, f.col, t.record + "." + f.name, f.name, s.value(r, f.col), f.typ}
				if !p.capture(func() { m[f.name] = p.read(f.typ, l) }) {
					p.checks = p.checks[:before]
					if t.mode == "one" {
						t.invalidIndex = true
					}
				}
			}
			for _, index := range split(t.key) {
				var values []any
				keys := strings.Split(index, "+")
				for _, k := range keys {
					v, ok := m[k]
					if !ok {
						t.invalidIndex = true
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
					f := t.field(keys[0])
					p.capture(func() {
						location{t, r, f.col, t.record + "." + f.name, f.name, s.value(r, f.col), f.typ}.err("data", "duplicate_key", "Duplicate key "+id)
					})
				}
				t.keys[id] = len(t.rows) + 1
			}
			t.rows = append(t.rows, m)
			count++
		}
		if t.mode == "one" && len(t.rows) != 1 {
			t.invalidIndex = true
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

func compilePattern(s string) *regexp.Regexp {
	re, e := regexp.Compile(s)
	if e != nil {
		coded("validation", "error.validator.regex.invalid", fmt.Sprintf("Invalid regular expression %s: %s", s, e))
	}
	return re
}

func (d *dtype) checkDefinition(parentSeps []string) {
	d.compileValidators()
	if len(d.args) > 0 || d.kind == "vec2" || d.kind == "vec3" {
		sep := d.sep()
		if d.kind == "map" && strings.ContainsRune(sep, ':') {
			coded("schema", "error.schema.separator_conflict", "Map entry separator cannot contain ':'")
		}
		for _, psep := range parentSeps {
			if strings.ContainsAny(sep, psep) {
				coded("schema", "error.schema.separator_conflict", fmt.Sprintf("Nested %s separator %q conflicts with outer separator %q", d.kind, sep, psep))
			}
		}
		if len(d.args) > 0 {
			parentSeps = append(slices.Clone(parentSeps), sep)
		}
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
			invalid("ref.singleton_unsupported", t.name)
		}
		f := t.field(key)
		if f == nil {
			invalid("ref.index_missing", t.name+"."+key)
		}
		if d.kind != f.typ.kind {
			invalid("ref.type_mismatch_"+t.mode+"_key", d.kind+" cannot reference "+t.name+"."+key)
		}
	}
	for _, child := range d.args {
		child.checkDefinition(parentSeps)
	}
}
