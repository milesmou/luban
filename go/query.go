package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Include only definitions reachable from the requested record type.
func (p *project) relatedTypes(info M, root *bean) {
	beans, enums, parents := M{}, M{}, M{}
	seen := map[*bean]bool{}
	var visit func(*dtype)
	var add func(*bean)
	add = func(b *bean) {
		if seen[b] {
			return
		}
		seen[b] = true
		fields := M{}
		for _, f := range b.fields {
			fields[f.name] = f.raw
			visit(f.typ)
		}
		if b != root {
			beans[b.name] = fields
		}
		if b.parent != "" {
			parents[b.name] = b.parent
			add(p.beans[b.parent])
		}
		if b.abstract {
			for _, c := range p.beans {
				if c.parent == b.name {
					add(c)
				}
			}
		}
	}
	visit = func(d *dtype) {
		if d.b != nil {
			add(d.b)
		}
		if d.e != nil && enums[d.e.name] == nil {
			items := M{}
			for _, item := range d.e.items {
				items[item["name"].(string)] = item["value"]
			}
			enums[d.e.name] = items
		}
		for _, child := range d.args {
			visit(child)
		}
	}
	add(root)
	if len(beans) > 0 {
		info["beans"] = beans
	}
	if len(enums) > 0 {
		info["enums"] = enums
	}
	if len(parents) > 0 {
		info["parents"] = parents
	}
}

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
	if len(p.args) > 0 && t.b.field(t.key) == nil {
		cli("get by ID requires a single primary key")
	}
	for _, key := range slices.Sorted(maps.Keys(p.filters)) {
		f := t.b.field(key)
		if f == nil || !p.active(f.groups) {
			cli("Unknown or hidden filter field %s", key)
		}
		if len(f.typ.args) > 0 || f.typ.b != nil {
			cli("Filter requires a scalar field: %s", key)
		}
		if f.typ.e != nil {
			if id, ok := f.typ.e.values[p.filters[key]]; ok {
				p.filters[key] = fmt.Sprint(id)
			}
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
	return json.RawMessage(p.data(t, "json", rows))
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
				if d.target != nil || len(d.alternatives) > 0 {
					refs := d.alternatives
					if len(refs) == 0 {
						refs = []*dtype{d}
					}
					for _, ref := range refs {
						if ref.target != target || fmt.Sprint(v) != id || isDefault(v) && strings.HasSuffix(ref.attrs["ref"], "?") {
							continue
						}
						if !ref.referenceExists(id) {
							continue
						}
						hit := M{"table": source.name, "field": path}
						if key, ok := row[source.key]; ok {
							hit["id"] = key
						} else {
							hit["record"] = i + 1
						}
						if ref.refIndex != "" {
							hit["index"] = ref.refIndex
						}
						hits = append(hits, hit)
						break
					}
				}
				if d.b != nil {
					obj := v.(M)
					b := d.b
					if b.abstract {
						b = p.beans[obj["$type"].(string)]
					}
					for _, f := range b.fields {
						if p.active(f.groups) {
							walk(f.typ, obj[f.name], join(path, f.name))
						}
					}
				} else if len(d.args) > 0 {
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
			walk(&dtype{b: source.b}, row, "")
		}
	}
	return hits
}
