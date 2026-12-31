package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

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
		sources := make(map[*table]bool, len(t.sources))
		for _, source := range t.sources {
			include(source)
			sources[source] = true
		}
		p.keep = func(u *table, _ M) bool { return sources[u] }
		p.validate(needed)
		return p.references(t, t.sources)
	}
	if len(p.args) > 0 && t.field(t.key) == nil {
		cli("get by ID requires a single primary key")
	}
	badField := func(option, code, name, detail string) {
		panic(M{"category": "cli", "code": "error.cli." + code, "table": t.name, "field": name, "option": option, "value": p.opt[strings.TrimPrefix(option, "--")], "message": detail + name})
	}
	for _, key := range slices.Sorted(maps.Keys(p.filters)) {
		f := t.field(key)
		if f == nil || !p.active(f.groups) {
			badField("--where", "invalid_filter_field", key, "Unknown or hidden filter field: ")
		}
		if len(f.typ.args) > 0 || f.typ.kind == "vec2" || f.typ.kind == "vec3" {
			badField("--where", "invalid_filter_type", key, "Filter requires a scalar field: ")
		}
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
	// Keep only matching rows, but validate every record and dependency.
	requested := map[string]bool{}
	for _, arg := range p.args {
		requested[lookupKey(t, arg)] = true
	}
	found := map[string]M{}
	countOnly := p.opt["count"] != nil
	matches := 0
	p.keep = func(u *table, row M) bool {
		if u != t {
			return false
		}
		if len(requested) == 0 && p.limit >= 0 && len(t.rows) >= p.limit {
			return false
		}
		var id string
		if len(requested) > 0 {
			id = keyText(row[t.key])
			if !requested[id] {
				return false
			}
		}
		for field, want := range p.filters {
			v := row[field]
			if v == nil && want != "null" || v != nil && keyText(v) != want {
				return false
			}
		}
		if len(requested) > 0 {
			found[id] = row
			return true
		}
		matches++
		return !countOnly && matches > p.offset
	}
	p.validate(needed)
	rows := t.rows
	if len(requested) > 0 {
		rows = nil
		for _, arg := range p.args {
			if row, ok := found[lookupKey(t, arg)]; ok {
				matches++
				if !countOnly && matches > p.offset && (p.limit < 0 || len(rows) < p.limit) {
					rows = append(rows, row)
				}
			}
		}
	}
	if countOnly {
		return M{"count": matches}
	}
	var w bytes.Buffer
	w.WriteByte('[')
	for i, row := range rows {
		if i > 0 {
			w.WriteByte(',')
		}
		p.queryRow(&w, fields, row)
	}
	w.WriteByte(']')
	return json.RawMessage(w.Bytes())
}

func (p *project) references(target *table, sources []*table) []M {
	hits := map[string][]M{}
	for _, arg := range p.args {
		hits[lookupKey(target, arg)] = []M{}
	}
	for _, source := range sources {
		for i, row := range source.rows {
			var walk func(*dtype, any, string)
			walk = func(d *dtype, v any, path string) {
				if v == nil {
					return
				}
				if d.target == target && !(isDefault(v) && strings.HasSuffix(d.attrs["ref"], "?")) {
					id := keyText(v)
					if _, ok := hits[id]; !ok {
						return
					}
					hit := M{"table": source.name, "field": path}
					if key, ok := row[source.key]; ok {
						hit["id"] = key
					} else {
						hit["record"] = i + 1
					}
					if d.refIndex != "" {
						hit["index"] = d.refIndex
					}
					hits[id] = append(hits[id], hit)
				}
				if len(d.args) > 0 {
					for n, elem := range v.([]any) {
						at := fmt.Sprintf("%s[%d]", path, n)
						if d.kind == "map" {
							pair := elem.([]any)
							walk(d.args[0], pair[0], at+".key")
							walk(d.args[1], pair[1], at+".value")
						} else {
							walk(d.args[0], elem, at)
						}
					}
				}
			}
			for _, f := range source.fields {
				if p.active(f.groups) {
					walk(f.typ, row[f.name], f.name)
				}
			}
		}
	}
	if len(p.args) == 1 {
		return hits[lookupKey(target, p.args[0])]
	}
	results := make([]M, 0, len(p.args))
	for _, arg := range p.args {
		results = append(results, M{"key": arg, "references": hits[lookupKey(target, arg)]})
	}
	return results
}

func (p *project) queryRow(w *bytes.Buffer, fields []*field, m M) {
	w.WriteByte('{')
	comma := false
	for _, f := range fields {
		if m[f.name] == nil || !p.active(f.groups) {
			continue
		}
		if comma {
			w.WriteByte(',')
		}
		comma = true
		w.Write(encode(f.name))
		w.WriteByte(':')
		w.Write(encode(m[f.name]))
	}
	w.WriteByte('}')
}
