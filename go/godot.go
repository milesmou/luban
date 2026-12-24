package main

import "strings"

func (g *generator) gdRead(d *dtype, x string) string {
	if d.e != nil {
		return "int(" + x + ")"
	}
	switch d.kind {
	case "short", "byte", "int", "long", "datetime":
		return "int(" + x + ")"
	}
	if d.b != nil {
		n := flatName(d.b.name)
		if d.b.abstract {
			return n + ".fromJson(" + x + ")"
		}
		return n + ".new(" + x + ")"
	}
	if d.kind == "map" {
		return x + ".reduce(func(m, pair): m[" + g.gdRead(d.args[0], "pair[0]") + "] = " + g.gdRead(d.args[1], "pair[1]") + "; return m, {})"
	}
	if len(d.args) > 0 {
		return x + ".map(func(v): return " + g.gdRead(d.args[0], "v") + ")"
	}
	return x
}
func (g *generator) godot() {
	g.line("@tool\nclass_name Schema\nextends RefCounted")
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
			g.line("    static func fromJson(src):\n        match src[\"$type\"]:")
			for _, c := range g.sortedBeans() {
				if g.concreteSubtype(c, b) {
					g.line("            %s: return %s.new(src)", quote(c.name), flatName(c.name))
				}
			}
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
			g.line("    var %s", f.name)
			x := "src.get(" + quote(f.name) + ")"
			expr := g.gdRead(f.typ, x)
			if f.typ.nullable {
				expr += " if " + x + " != null else null"
			}
			init = append(init, "self."+f.name+" = "+expr)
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
		g.line("    func _init(src):\n        for entry in src:\n            var row = %s.new(entry)\n            rows.append(row)", flatName(t.b.name))
		switch t.mode {
		case "map":
			g.line("            by_key[row.%s] = row\n    func get_data_map(): return by_key\n    func get_item(key): return by_key.get(key)", t.key)
		case "one":
			g.line("    func get_data(): return rows[0]")
			for _, f := range t.b.fields {
				if g.active(f.groups) {
					g.line("    var %s:\n        get: return rows[0].%s", f.name, f.name)
				}
			}
		case "list":
			if len(split(t.key)) > 1 {
				for _, k := range split(t.key) {
					g.line("            _%s_data_map[row.%s] = row", k, k)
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
