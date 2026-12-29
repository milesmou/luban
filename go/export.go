package main

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
)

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
	if len(d.args) > 0 {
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
		return
	}
	switch d.kind {
	case "string":
		x := v.(string)
		w.size(len(x))
		w.WriteString(x)
	case "bool":
		w.flag(v.(bool))
	case "byte":
		w.WriteByte(byte(v.(int64)))
	case "float", "double", "vec2", "vec3":
		check(binary.Write(w, binary.LittleEndian, v))
	case "short":
		w.number(v.(int64), 2)
	case "long", "datetime":
		w.number(v.(int64), 8)
	default:
		w.number(v.(int64), 4)
	}
}

func (p *project) binData(t *table) []byte {
	var w buffer
	w.size(len(t.rows))
	for _, row := range t.rows {
		for _, f := range t.fields {
			if p.active(f.groups) {
				p.binary(&w, f.typ, row[f.name])
			}
		}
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
	for _, f := range t.fields {
		fields[f.name] = f.raw
		m := M{}
		put(m, "comment", f.comment)
		if len(f.groups) > 0 {
			m["groups"] = f.groups
		}
		if len(m) > 0 {
			details[f.name] = m
		}
	}
	info := t.summary()
	info["bean"] = t.record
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
	return info
}
func (p *project) describe() M {
	tables := []M{}
	for _, t := range p.visible() {
		m := M{
			"name":           short(t.name),
			"fullName":       t.name,
			"namespace":      ns(t.name),
			"source":         t.s.source(),
			"groups":         append([]string{}, t.groups...),
			"valueType":      t.record,
			"mode":           t.mode,
			"index":          t.key,
			"outputDataFile": t.out,
		}
		put(m, "comment", t.comment)
		fields := []M{}
		for _, f := range t.fields {
			item := M{"name": f.name, "type": f.raw, "groups": append([]string{}, f.groups...)}
			put(item, "comment", f.comment)
			fields = append(fields, item)
		}
		m["fields"] = fields
		tables = append(tables, m)
	}
	return M{"version": 2, "target": p.target, "manager": p.manager, "topModule": p.module, "groups": p.groups, "tables": tables}
}
