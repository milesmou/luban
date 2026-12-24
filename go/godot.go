package main

import (
	"strings"
)

func (g *generator) gdRead(d *dtype) string {
	if d.b != nil {
		name := flatName(d.b.name)
		if d.b.abstract {
			return name + ".from_bin(src)"
		}
		return name + ".new(src)"
	}
	if d.e != nil {
		return "src.read_int()"
	}
	switch d.kind {
	case "map":
		return "src.read_map(func(): return " + g.gdRead(d.args[0]) + ", func(): return " + g.gdRead(d.args[1]) + ")"
	case "array", "set", "list":
		return "src.read_array(func(): return " + g.gdRead(d.args[0]) + ")"
	case "datetime":
		return "src.read_long()"
	default:
		return "src.read_" + d.kind + "()"
	}
}

func (g *generator) godot() {
	g.line("@tool\nclass_name Schema\nextends RefCounted")
	g.line("")
	g.render("gd-buffer", nil)
	for _, e := range g.enumerations() {
		g.line("\nenum %s {", flatName(e.name))
		for _, v := range e.items {
			g.line("    %s = %v,", v["name"], v["value"])
		}
		g.line("}")
	}
	for _, b := range g.sortedBeans() {
		g.line("\nclass %s:", flatName(b.name))
		if b.parent != "" {
			g.line("    extends %s", flatName(b.parent))
		}
		if b.abstract {
			g.line("    static func from_bin(src):\n        match src.read_int():")
			for _, c := range g.sortedBeans() {
				if g.concreteSubtype(c, b) {
					g.line("            %d: return %s.new(src)", typeID(c.name), flatName(c.name))
				}
			}
			g.line("        src.fail(\"Unknown subtype of %s\")", flatName(b.name))
			g.line("        return null")
		}
		if b.parent == "" {
			g.line("    var __type_id__ = %d\n    func get_type_id(): return __type_id__", typeID(b.name))
		}
		var init []string
		if b.parent != "" {
			init = append(init, "super(src)", "self.__type_id__ = "+string(encode(typeID(b.name))))
		}
		for _, f := range b.fields {
			if f.host != b.name || !g.active(f.groups) {
				continue
			}
			g.line("    var %s", g.fieldName(f.name))
			expr := g.gdRead(f.typ)
			if f.typ.nullable {
				expr += " if src.read_bool() else null"
			}
			init = append(init, "self."+g.fieldName(f.name)+" = "+expr)
		}
		if len(init) == 0 {
			init = append(init, "pass")
		}
		g.line("    func _init(src):\n        %s", strings.Join(init, "\n        "))
	}
	for _, t := range g.visible() {
		g.line("\nclass %s:\n    var rows = []\n    var by_key = {}", flatName(t.name))
		if len(split(t.key)) > 1 {
			for _, key := range split(t.key) {
				g.line("    var _%s_data_map = {}", key)
			}
		}
		g.line("    func _init(src):\n        for i in src.read_size():\n            var row = %s.new(src)\n            if not src.error.is_empty(): return", flatName(t.b.name))
		g.line("            rows.append(row)")
		switch t.mode {
		case "map":
			g.line("            by_key[row.%s] = row\n    func get_data_map(): return by_key\n    func get_item(key): return by_key.get(key)", g.fieldName(t.key))
		case "one":
			g.line("    func get_data(): return rows[0]")
			for _, f := range t.b.fields {
				if g.active(f.groups) {
					g.line("    var %s:\n        get: return rows[0].%s", g.fieldName(f.name), g.fieldName(f.name))
				}
			}
		case "list":
			if len(split(t.key)) > 1 {
				for _, k := range split(t.key) {
					g.line("            _%s_data_map[row.%s] = row", k, g.fieldName(k))
				}
				for _, k := range split(t.key) {
					g.line("    func get_%s_data_map(): return _%s_data_map\n    func get_item_by_%s(key): return _%s_data_map.get(key)", k, k, k, k)
				}
			} else {
				g.line("    func get_item(index): return rows[index]")
			}
		}
		g.line("    func get_data_list(): return rows")
	}
	g.line("")
	g.managerCode()
}
