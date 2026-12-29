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
	byName := map[string]*table{}
	for _, u := range p.tables {
		byName[u.name] = u
	}
	needed := map[*table]bool{}
	var include func(*table)
	include = func(u *table) {
		if needed[u] {
			return
		}
		needed[u] = true
		for _, name := range u.deps {
			include(byName[name])
		}
	}
	include(t)
	if p.action == "refs" {
		var sources []*table
		for _, u := range p.visible() {
			if slices.Contains(u.deps, t.name) {
				include(u)
				sources = append(sources, u)
			}
		}
		p.validate(needed)
		return p.references(t, sources, p.args[0])
	}
	if len(p.args) > 0 && t.field(t.key) == nil {
		cli("get by ID requires a single primary key")
	}
	for _, key := range slices.Sorted(maps.Keys(p.filters)) {
		f := t.field(key)
		if f == nil || !p.active(f.groups) {
			cli("Unknown or hidden filter field %s", key)
		}
		if len(f.typ.args) > 0 || f.typ.kind == "vec2" || f.typ.kind == "vec3" {
			cli("Filter requires a scalar field: %s", key)
		}
	}
	p.validate(needed)
	rows := t.rows
	if len(p.args) > 0 {
		rows = nil
		for _, id := range p.args {
			if n := t.keys[t.key+"="+id]; n != 0 {
				rows = append(rows, t.rows[n-1])
			}
		}
	}
	if len(p.filters) > 0 {
		var matched []M
	outer:
		for _, row := range rows {
			for field, want := range p.filters {
				v := row[field]
				if v == nil && want != "null" || v != nil && fmt.Sprint(v) != want {
					continue outer
				}
			}
			matched = append(matched, row)
		}
		rows = matched
	}
	rows = rows[min(p.offset, len(rows)):]
	if p.limit >= 0 && p.limit < len(rows) {
		rows = rows[:p.limit]
	}
	var w bytes.Buffer
	w.WriteByte('[')
	for i, row := range rows {
		if i > 0 {
			w.WriteByte(',')
		}
		p.queryRow(&w, t, row)
	}
	w.WriteByte(']')
	return json.RawMessage(w.Bytes())
}

func (p *project) references(target *table, sources []*table, id string) []M {
	hits := []M{}
	for _, source := range sources {
		for i, row := range source.rows {
			var walk func(*dtype, any, string)
			walk = func(d *dtype, v any, path string) {
				if v == nil {
					return
				}
				if d.target == target && fmt.Sprint(v) == id && !(isDefault(v) && strings.HasSuffix(d.attrs["ref"], "?")) && d.referenceExists(id) {
					hit := M{"table": source.name, "field": path}
					if key, ok := row[source.key]; ok {
						hit["id"] = key
					} else {
						hit["record"] = i + 1
					}
					if d.refIndex != "" {
						hit["index"] = d.refIndex
					}
					hits = append(hits, hit)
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
	return hits
}

func (p *project) queryRow(w *bytes.Buffer, t *table, m M) {
	w.WriteByte('{')
	comma := false
	for _, f := range t.fields {
		if m[f.name] == nil || !p.active(f.groups) {
			continue
		}
		if comma {
			w.WriteByte(',')
		}
		comma = true
		w.Write(encode(f.name))
		w.WriteByte(':')
		p.queryValue(w, f.typ, m[f.name])
	}
	w.WriteByte('}')
}
func (p *project) queryValue(w *bytes.Buffer, d *dtype, v any) {
	if v == nil {
		w.WriteString("null")
		return
	}
	if len(d.args) > 0 {
		w.WriteByte('[')
		for i, x := range v.([]any) {
			if i > 0 {
				w.WriteByte(',')
			}
			if len(d.args) == 1 {
				p.queryValue(w, d.args[0], x)
			} else {
				w.WriteByte('[')
				for j, y := range x.([]any) {
					if j > 0 {
						w.WriteByte(',')
					}
					p.queryValue(w, d.args[j], y)
				}
				w.WriteByte(']')
			}
		}
		w.WriteByte(']')
		return
	}
	w.Write(encode(v))
}
