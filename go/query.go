package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

func (p *project) queryValue(t *table, f *field, raw, opt string) any {
	d := &dtype{kind: f.typ.kind, nullable: f.typ.nullable}
	l := location{t: t, field: f.name, path: opt, raw: raw, query: true, typ: d}
	if raw == "" && !d.nullable && d.kind != "string" {
		l.err("cli", "invalid_query_value", "Empty query value")
	}
	return p.read(d, l)
}
func (p *project) query(t *table) any {
	needed := map[*table]bool{}
	var include func(*table)
	include = func(u *table) {
		if needed[u] {
			return
		}
		needed[u] = true
		for _, name := range u.deps {
			include(p.byName[name])
		}
	}
	include(t)
	if p.action == "refs" {
		for _, source := range t.sources {
			include(source)
		}
		return p.references(t, needed)
	}
	key := t.field(t.key)
	if len(p.args) > 0 && key == nil {
		optionError("missing_primary_key", "get", t.business)
	}
	filters := map[int]any{}
	badField := func(option, code, name, detail string) {
		panic(M{"category": "cli", "code": "error.cli." + code, "table": t.business, "field": name, "option": option, "value": p.opt[strings.TrimPrefix(option, "--")], "message": detail + name})
	}
	for _, key := range slices.Sorted(maps.Keys(p.filters)) {
		f := t.field(key)
		if f == nil || !p.active(f.groups) {
			badField("--where", "invalid_filter_field", key, "Unknown or hidden filter field: ")
		}
		if len(f.typ.args) > 0 || f.typ.kind == "vec2" || f.typ.kind == "vec3" {
			badField("--where", "invalid_filter_type", key, "Filter requires a scalar field: ")
		}
		filters[f.col] = p.queryValue(t, f, p.filters[key], "--where")
	}
	fields := t.fields
	if p.opt["fields"] != nil {
		fields = nil
		seen := map[string]bool{}
		for _, list := range p.opt["fields"] {
			for _, name := range strings.Split(list, ",") {
				f := t.field(name)
				if f == nil || !p.active(f.groups) || seen[name] {
					badField("--fields", "invalid_projection", name, "Unknown, hidden or duplicate field: ")
				}
				seen[name] = true
				fields = append(fields, f)
			}
		}
	}
	args := make([]string, len(p.args))
	requested := map[string]bool{}
	for i, arg := range p.args {
		args[i] = keyText(p.queryValue(t, key, arg, "get"))
		requested[args[i]] = true
	}
	found := map[string][]any{}
	countOnly := p.opt["count"] != nil
	matches, emitted := 0, 0
	var w bytes.Buffer
	w.WriteByte('[')
	emit := func(row []any) {
		matches++
		if countOnly || matches <= p.offset || p.limit >= 0 && emitted >= p.limit {
			return
		}
		if emitted > 0 {
			w.WriteByte(',')
		}
		p.queryRow(&w, fields, row)
		emitted++
	}
	p.visit = func(u *table, row []any, _ int, _ []refCheck) {
		if u != t {
			return
		}
		for col, want := range filters {
			if row[col] != want {
				return
			}
		}
		if len(args) == 0 {
			emit(row)
			return
		}
		id := keyText(row[key.col])
		if requested[id] {
			if countOnly {
				found[id] = nil
			} else {
				found[id] = slices.Clone(row)
			}
		}
	}
	p.validate(needed)
	for _, id := range args {
		if row, ok := found[id]; ok {
			emit(row)
		}
	}
	if countOnly {
		return M{"count": matches}
	}
	w.WriteByte(']')
	return json.RawMessage(w.Bytes())
}

func (p *project) references(target *table, needed map[*table]bool) []M {
	hits := map[string][]M{}
	args := slices.Clone(p.args)
	key := target.field(target.key)
	for i, arg := range args {
		if key != nil {
			args[i] = keyText(p.queryValue(target, key, arg, "refs"))
		}
		hits[args[i]] = []M{}
	}
	p.visit = func(source *table, row []any, record int, checks []refCheck) {
		for _, check := range checks {
			l := check.loc
			if l.typ.target != target {
				continue
			}
			if _, ok := hits[check.value]; !ok {
				continue
			}
			h := M{"table": source.business, "field": strings.TrimPrefix(l.path, source.record+".")}
			if key := source.field(source.key); key != nil {
				h["id"] = row[key.col]
			} else {
				h["record"] = record
			}
			put(h, "index", l.typ.refIndex)
			hits[check.value] = append(hits[check.value], h)
		}
	}
	p.validate(needed)
	results := make([]M, len(args))
	for i, arg := range args {
		results[i] = M{"key": p.args[i], "references": hits[arg]}
	}
	return results
}
func (p *project) queryRow(w *bytes.Buffer, fields []*field, m []any) {
	w.WriteByte('{')
	comma := false
	for _, f := range fields {
		if m[f.col] == nil || !p.active(f.groups) {
			continue
		}
		if comma {
			w.WriteByte(',')
		}
		comma = true
		w.Write(encode(f.name))
		w.WriteByte(':')
		w.Write(encode(m[f.col]))
	}
	w.WriteByte('}')
}
