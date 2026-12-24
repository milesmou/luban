package main

import (
	"bytes"
	"encoding/binary"

	"maps"
	"slices"
	"strings"
	"unicode/utf16"
)

func typeID(name string) int32 {
	var v int32
	for _, c := range utf16.Encode([]rune(name)) {
		v = 31*v + int32(c)
	}
	return v
}

type buffer struct{ bytes.Buffer }

// The first byte counts additional big-endian bytes in its leading ones.
// Short uses FF as an escape; int and long use F0 and FF respectively.
func (w *buffer) number(v int64, width int) {
	x := uint64(v)
	n := 0
	for n < width && x >= uint64(1)<<(7*(n+1)) {
		n++
	}
	h := byte(0xff << (8 - n))
	if n == width {
		if width == 2 {
			h = 255
		}
	} else {
		h |= byte(x >> (8 * n))
	}
	w.WriteByte(h)
	for i := n - 1; i >= 0; i-- {
		w.WriteByte(byte(x >> (8 * i)))
	}
}
func (w *buffer) size(n int) { w.number(int64(n), 4) }
func (w *buffer) flag(v bool) {
	if v {
		w.WriteByte(1)
	} else {
		w.WriteByte(0)
	}
}
func (p *project) binary(w *buffer, d *dtype, v any) {
	if d.nullable {
		w.flag(v != nil)
		if v == nil {
			return
		}
	}
	switch {
	case d.b != nil:
		b := d.b
		m := v.(M)
		if b.abstract {
			b = p.beans[m["$type"].(string)]
			w.number(int64(typeID(b.name)), 4)
		}
		for _, f := range b.fields {
			if p.active(f.groups) {
				p.binary(w, f.typ, m[f.name])
			}
		}
	case len(d.args) > 0:
		a := v.([]any)
		w.size(len(a))
		for _, x := range a {
			if len(d.args) == 1 {
				p.binary(w, d.args[0], x)
			} else {
				for i, y := range x.([]any) {
					p.binary(w, d.args[i], y)
				}
			}
		}
	default:
		switch d.kind {
		case "string":
			x := v.(string)
			w.size(len(x))
			w.WriteString(x)
		case "bool":
			w.flag(v.(bool))
		case "byte":
			w.WriteByte(byte(v.(int64)))
		case "float", "double":
			check(binary.Write(w, binary.LittleEndian, v))
		case "short":
			w.number(v.(int64), 2)
		case "long", "datetime":
			w.number(v.(int64), 8)
		default:
			w.number(v.(int64), 4)
		}
	}
}

func (p *project) binData(t *table) []byte {
	d := &dtype{b: t.b}
	var w buffer
	w.size(len(t.rows))
	for _, row := range t.rows {
		p.binary(&w, d, row)
	}
	return w.Bytes()
}
func (p *project) visible() []*table {
	var out []*table
	for _, t := range p.tables {
		if p.active(t.groups) {
			out = append(out, t)
		}
	}
	return out
}
func (p *project) inspect() any {
	switch p.action {
	case "list":
		a := []M{}
		for _, t := range p.visible() {
			a = append(a, t.summary())
		}
		slices.SortFunc(a, func(x, y M) int { return strings.Compare(x["name"].(string), y["name"].(string)) })
		return a
	case "schema":
		return p.describe()
	}
	t := p.find(p.name)
	switch p.action {
	case "get", "refs":
		return p.query(t)
	case "info":
		if len(p.args) == 0 {
			return p.info(t)
		}
		result := []M{p.info(t)}
		for _, name := range p.args {
			result = append(result, p.info(p.find(name)))
		}
		return result
	}
	panic("unreachable action")
}

func (p *project) info(t *table) M {
	fields, details := M{}, M{}
	users := []string{}
	for _, u := range p.visible() {
		if slices.Contains(u.deps, t.name) {
			users = append(users, u.name)
		}
	}
	slices.Sort(users)
	for _, f := range t.b.fields {
		fields[f.name] = f.raw
		m := M{}
		if len(f.tags) > 0 {
			m["tags"] = f.tags
		}
		put(m, "comment", f.comment)
		if len(f.groups) > 0 {
			m["groups"] = f.groups
		}
		if len(m) > 0 {
			details[f.name] = m
		}
	}
	info := t.summary()
	info["bean"] = t.b.name
	info["mode"] = t.mode
	info["fields"] = fields
	info["dependencies"] = t.deps
	info["dependents"] = users
	put(info, "comment", t.comment)
	if len(details) > 0 {
		info["details"] = details
	}
	if len(t.groups) > 0 {
		info["groups"] = t.groups
	}
	p.relatedTypes(info, t.b)
	return info
}
func (p *project) sortedBeans() []*bean {
	names := slices.SortedFunc(maps.Keys(p.beans), func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	var all []*bean
	seen := map[string]bool{}
	var add func(*bean)
	add = func(b *bean) {
		if seen[b.name] || !p.active(b.groups) {
			return
		}
		seen[b.name] = true
		if b.parent != "" {
			add(p.beans[b.parent])
		}
		all = append(all, b)
		for _, child := range names {
			if p.beans[child].parent == b.name {
				add(p.beans[child])
			}
		}
	}
	for _, name := range names {
		if p.beans[name].parent == "" {
			add(p.beans[name])
		}
	}
	return all
}
func (p *project) describe() M {
	tables, beans, enums := []M{}, []M{}, []M{}
	base := func(name, c string, g []string, s *sheet) M {
		m := M{"name": short(name), "fullName": name, "namespace": ns(name), "source": s.source(), "groups": append([]string{}, g...)}
		put(m, "comment", c)
		return m
	}
	for _, t := range p.visible() {
		m := base(t.name, t.comment, t.groups, t.src)
		put(m, "variant", t.variant)
		if len(t.tags) > 0 {
			m["tags"] = t.tags
		}
		m["valueType"] = t.b.name
		m["mode"] = t.mode
		m["index"] = t.key
		m["inputFiles"] = t.inputFiles()
		m["readSchemaFromFile"] = t.b.src == t.s
		m["outputDataFile"] = t.out
		tables = append(tables, m)
	}
	for _, b := range p.sortedBeans() {
		m := base(b.name, b.comment, b.groups, b.src)
		m["isAbstract"] = b.abstract
		put(m, "parent", b.parent)
		if b.abstract {
			var children []string
			for _, n := range p.order {
				if p.beans[n].parent == b.name {
					children = append(children, n)
				}
			}
			m["children"] = children
		}
		fields := []M{}
		for _, f := range b.fields {
			item := M{"name": f.name, "type": f.raw, "hostType": f.host, "groups": append([]string{}, f.groups...)}
			if len(f.variants) > 0 {
				item["variants"] = f.variants
			}
			if len(f.tags) > 0 {
				item["tags"] = f.tags
			}
			put(item, "comment", f.comment)
			fields = append(fields, item)
		}
		m["fields"] = fields
		beans = append(beans, m)
	}
	for _, name := range slices.Sorted(maps.Keys(p.enums)) {
		e := p.enums[name]
		if !p.active(e.groups) {
			continue
		}
		m := base(name, e.comment, e.groups, e.src)
		m["items"] = e.items
		m["isFlags"] = e.flags
		enums = append(enums, m)
	}
	return M{"version": 2, "target": p.target, "manager": p.manager, "topModule": p.module, "groups": p.groups, "tables": tables, "beans": beans, "enums": enums}
}
