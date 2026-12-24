package main

import (
	"embed"
	"fmt"
	"maps"
	"slices"
	"strings"
	"text/template"
)

//go:embed templates/*
var sources embed.FS
var templates = template.Must(template.ParseFS(sources, "templates/*.tmpl"))

type generator struct {
	*project
	lang string
	ts   bool
	strings.Builder
}

func (g *generator) line(format string, a ...any) { fmt.Fprintf(&g.Builder, format+"\n", a...) }
func (g *generator) take() []byte                 { v := []byte(g.String()); g.Reset(); return v }
func (g *generator) render(name string, data any) {
	check(templates.ExecuteTemplate(&g.Builder, name+".tmpl", data))
}
func pas(s string) string {
	var v string
	for _, a := range strings.Split(s, "_") {
		if a != "" {
			v += strings.ToUpper(a[:1]) + a[1:]
		}
	}
	return v
}
func camel(s string) string {
	v := pas(s)
	if v == "" {
		return ""
	}
	return strings.ToLower(v[:1]) + v[1:]
}
func (g *generator) fieldName(s string) string {
	style := g.opt.val("fieldNaming", "original")
	if style == "language" {
		switch g.lang {
		case "cs":
			style = "PascalCase"
		case "js", "ts":
			style = "camelCase"
		}
	}
	switch style {
	case "camelCase":
		return camel(s)
	case "PascalCase":
		return pas(s)
	case "snake_case":
		var out strings.Builder
		upper := func(c byte) bool { return c >= 'A' && c <= 'Z' }
		for i := 0; i < len(s); i++ {
			c := s[i]
			if upper(c) {
				// Split both itemID and HTTPServer at the word boundary.
				if i > 0 && s[i-1] != '_' && (!upper(s[i-1]) || i+1 < len(s) && s[i+1] >= 'a' && s[i+1] <= 'z') {
					out.WriteByte('_')
				}
				c += 'a' - 'A'
			}
			out.WriteByte(c)
		}
		return out.String()
	}
	return s
}

func quote(s string) string { return string(encode(s)) }
func (g *generator) managerCode() {
	var tables []M
	var files []string
	for _, t := range g.visible() {
		var deps []string
		for _, name := range t.deps {
			deps = append(deps, quote(short(name)))
		}
		file := quote(t.out)
		files = append(files, file)
		typ := t.name
		if g.lang == "gd" || g.lang == "js" {
			typ = flatName(t.name)
		}
		tables = append(tables, M{"Type": typ, "Name": short(t.name), "Prop": camel(short(t.name)), "File": file, "Refs": strings.Join(deps, ", ")})
	}
	version := g.opt.val("dataVersion", "")
	if version != "" {
		version = quote(version)
	}
	name := g.manager
	if g.lang == "gd" {
		name = pas(strings.ReplaceAll(g.module, ".", "_")) + name
	}
	g.render(g.lang+"-manager", M{"Tables": tables, "Manager": name, "Version": version, "Files": strings.Join(files, ", ")})
}
func (p *project) code(lang string) map[string][]byte {
	g := &generator{project: p, lang: lang, ts: lang == "ts"}
	seen := map[string]bool{}
	for _, t := range p.visible() {
		name := short(t.name)
		if seen[name] {
			panic(M{"code": "error.def.table.duplicate_name", "category": "schema", "message": "Duplicate table " + name})
		}
		seen[name] = true
	}
	g.checkNames()
	switch g.lang {
	case "cs":
		return g.csharp()
	case "gd":
		g.godot()
	default:
		g.script()
	}
	return map[string][]byte{"schema." + g.lang: g.take()}
}
func (g *generator) enumerations() []*enum {
	var out []*enum
	for _, key := range slices.Sorted(maps.Keys(g.enums)) {
		if g.active(g.enums[key].groups) {
			out = append(out, g.enums[key])
		}
	}
	return out
}
func (g *generator) ann(t string) string {
	if g.ts {
		return ": " + t
	}
	return ""
}
func flatName(n string) string { return pas(strings.ReplaceAll(ns(n), ".", "_")) + short(n) }
func (g *generator) declaration(n string) string {
	if g.ts {
		return short(n)
	}
	return flatName(n)
}
func (g *generator) jsName(n string) string {
	if g.ts {
		return n
	}
	return flatName(n)
}
func (g *generator) namespace(n string) func() {
	if g.ts && ns(n) != "" {
		g.line("export namespace %s {", ns(n))
		return func() { g.line("}") }
	}
	return func() {}
}
func (g *generator) jsType(d *dtype) string {
	var s string
	switch {
	case d.b != nil:
		s = g.jsName(d.b.name)
	case d.e != nil:
		s = g.jsName(d.e.name)
	case d.kind == "set":
		s = "Set<" + g.jsType(d.args[0]) + ">"
	case d.kind == "map":
		s = "Map<" + g.jsType(d.args[0]) + ", " + g.jsType(d.args[1]) + ">"
	case len(d.args) > 0:
		s = g.jsType(d.args[0]) + "[]"
	case d.kind == "string":
		s = "string"
	case d.kind == "bool":
		s = "boolean"
	default:
		s = "number"
	}
	if d.nullable {
		s += " | undefined"
	}
	return s
}
func (g *generator) jsRead(d *dtype) string {
	if d.nullable {
		a := *d
		a.nullable = false
		return "(src.readBool() ? " + g.jsRead(&a) + " : undefined)"
	}
	if d.b != nil {
		n := g.jsName(d.b.name)
		if d.b.abstract {
			return n + ".constructorFrom(src)"
		}
		return "new " + n + "(src)"
	}
	if len(d.args) > 0 {
		source := "Array.from({length: src.readSize()})"
		if d.kind == "map" {
			pair := "[" + g.jsRead(d.args[0]) + "," + g.jsRead(d.args[1]) + "]"
			if g.ts {
				pair += " as [" + g.jsType(d.args[0]) + "," + g.jsType(d.args[1]) + "]"
			}
			return "new Map(" + source + ".map(() => " + pair + "))"
		}
		expr := source + ".map(() => " + g.jsRead(d.args[0]) + ")"
		if d.kind == "set" {
			return "new Set(" + expr + ")"
		}
		return expr
	}
	kind := pas(d.kind)
	if d.e != nil {
		kind = "Int"
	}
	if d.kind == "long" || d.kind == "datetime" {
		kind = "LongAsNumber"
	}
	return "src.read" + kind + "()"
}
func (g *generator) script() {
	g.render(g.lang+"-buffer", nil)
	if g.ts {
		g.render("ts-map", nil)
	}
	for _, e := range g.enumerations() {
		end := g.namespace(e.name)
		if g.ts {
			g.line("export enum %s {", g.declaration(e.name))
		} else {
			g.line("export const %s = {", g.declaration(e.name))
		}
		for _, i := range e.items {
			g.line("  %s %s %v,", i["name"], map[bool]string{true: "=", false: ":"}[g.ts], i["value"])
		}
		g.line("}")
		end()
	}
	for _, b := range g.sortedBeans() {
		end := g.namespace(b.name)
		name := g.declaration(b.name)
		parent := ""
		if b.parent != "" {
			parent = " extends " + g.jsName(b.parent)
		}
		mod := ""
		if g.ts && b.abstract {
			mod = "abstract "
		}
		g.line("export %sclass %s%s {", mod, name, parent)
		if b.abstract {
			g.line("  static constructorFrom(src%s)%s { switch (src.readInt()) {", g.ann("ByteBuf"), g.ann(name))
			for _, c := range g.sortedBeans() {
				if g.concreteSubtype(c, b) {
					id := typeID(c.name)
					g.line("    case %v: return new %s(src)", id, g.jsName(c.name))
				}
			}
			g.line("    default: throw new Error('Invalid subtype')\n  }}")
		}
		var init, resolve []string
		if parent != "" {
			init = append(init, "super(src)")
			resolve = append(resolve, "super.resolve(tables)")
		}
		for _, f := range b.fields {
			if f.host != b.name || !g.active(f.groups) {
				continue
			}
			n := g.fieldName(f.name)
			d := f.typ
			if g.ts {
				g.line("  readonly %s: %s", n, g.jsType(d))
			}
			init = append(init, "this."+n+" = "+g.jsRead(d))
			if t := d.target; t != nil && t.mode == "map" && len(d.args) == 0 {
				if g.ts {
					g.line("  %s_ref: %s | undefined", n, g.jsName(t.b.name))
				}
				key := "this." + n
				if g.ts && d.nullable {
					key += "!"
				}
				resolve = append(resolve, "this."+n+"_ref = tables."+short(t.name)+".get("+key+")")
			}
			if d.b != nil {
				resolve = append(resolve, "if (this."+n+") this."+n+".resolve(tables)")
			}
			if len(d.args) > 0 {
				child := d.args[len(d.args)-1]
				if child.b != nil {
					resolve = append(resolve, "this."+n+".forEach(v => v.resolve(tables))")
				}
				if key := d.attrs["index"]; key != "" {
					if g.ts {
						g.line("  readonly %s_Index: Map<%s,%s>", n, g.jsType(child.b.field(key).typ), g.jsType(child))
					}
					init = append(init, "this."+n+"_Index = new Map(this."+n+".map(v => [v."+g.fieldName(key)+",v]))")
				}
			}
		}
		g.line("  constructor(src%s) {\n    %s\n  }", g.ann("ByteBuf"), strings.Join(init, "\n    "))
		g.line("  resolve(tables%s) {\n    %s\n  }\n}", g.ann(g.manager), strings.Join(resolve, "\n    "))
		end()
	}
	for _, t := range g.visible() {
		end := g.namespace(t.name)
		g.jsTable(t)
		end()
	}
	g.managerCode()
}
func (g *generator) jsTable(t *table) {
	bean := g.jsName(t.b.name)
	g.line("export class %s {", g.declaration(t.name))
	if g.ts {
		g.line("  private readonly rows: ReadonlyArray<%s>", bean)
	}
	var init, methods []string
	init = append(init, "this.rows = Object.freeze(Array.from({length: src.readSize()}, () => new "+bean+"(src)))")
	if t.mode == "one" {
		init = append(init, "if (this.rows.length !== 1) throw new Error('Expected one row')")
		g.line("  getData() { return this.rows[0] }")
		for _, f := range t.b.fields {
			if g.active(f.groups) {
				n := g.fieldName(f.name)
				g.line("  get %s() { return this.getData().%s }", n, n)
				if f.typ.target != nil && f.typ.target.mode == "map" {
					g.line("  get %s_ref() { return this.getData().%s_ref }", n, n)
				}
			}
		}
	} else {
		g.line("  getDataList() { return this.rows }")
	}
	indexes := split(t.key)
	for i, index := range indexes {
		var params, keys, values []string
		typ := "string"
		for j, key := range strings.Split(index, "+") {
			n := g.fieldName(key)
			v := fmt.Sprintf("k%d", j)
			typ = g.jsType(t.b.field(key).typ)
			params = append(params, v+g.ann(typ))
			keys = append(keys, v)
			values = append(values, "row."+n)
		}
		k, v := keys[0], values[0]
		if len(keys) > 1 {
			typ = "string"
			k = "JSON.stringify([" + strings.Join(keys, ",") + "])"
			v = "JSON.stringify([" + strings.Join(values, ",") + "])"
		}
		id := fmt.Sprintf("index%d", i)
		fn := "get"
		if len(indexes) > 1 {
			fn += "By" + pas(index)
		}
		if g.ts {
			g.line("  private readonly %s = new Map<%s,%s>()", id, typ, bean)
		} else {
			init = append(init, "this."+id+" = new Map()")
		}
		init = append(init, "for (const row of this.rows) this."+id+".set("+v+",row)")
		methods = append(methods, "  "+fn+"("+strings.Join(params, ",")+") { return this."+id+".get("+k+") }")
		if t.mode == "map" {
			expr := "this." + id
			if g.ts {
				expr = "_readonlyMap(" + expr + ")"
			}
			g.line("  getDataMap() { return %s }", expr)
		}
	}
	g.line("  constructor(src%s) {\n    %s\n  }\n%s", g.ann("ByteBuf"), strings.Join(init, "\n    "), strings.Join(methods, "\n"))
	g.line("  resolve(tables%s) { for (const row of this.rows) row.resolve(tables) }\n}", g.ann(g.manager))
}

// Match CodeTargetBase.ValidationTypeNames and each target's reserved set.
var keywords = map[string]string{
	"cs": " abstract as base bool break byte case catch char checked class const continue decimal default delegate do double else enum event explicit extern false finally fixed float for foreach goto if implicit in int interface internal is lock long namespace new null object operator out override params private protected public readonly ref return sbyte sealed short sizeof stackalloc static string struct switch this throw true try typeof uint ulong unchecked unsafe ushort using virtual void volatile while ",
	"ts": " abstract as any boolean break case catch class const continue debugger declare default delete do else enum export extends false finally for from function get if implements import in instanceof interface let module namespace new null number object package private protected public require return set static string super switch symbol this throw true try type typeof undefined var void while with yield ",
	"js": " class function var let const if else switch case default for while do break continue return try catch finally throw new delete typeof instanceof void this super extends import export from as in of await async yield with debugger static get set enum implements interface package private protected public ",
	"gd": " and as assert break class const continue elif else enum extends for if in is pass return self static while ",
}

func (g *generator) checkNames() {
	check := func(n, prefix string) {
		if g.lang == "gd" && (prefix == "" || prefix == "bean_" || prefix == "enum_") && flatName(n) == "ByteBuf" {
			coded("codegen", "error.codegen."+prefix+"preserved_keyword", n+" conflicts with embedded ByteBuf")
		}
		parts := strings.Split(n, ".")
		for i, part := range parts {
			if strings.Contains(keywords[g.lang], " "+part+" ") {
				if i < len(parts)-1 {
					prefix += "namespace_"
				}
				coded("codegen", "error.codegen."+prefix+"preserved_keyword", n+" contains reserved keyword "+part)
			}
		}
	}
	for _, t := range g.visible() {
		check(t.name, "")
	}
	for _, b := range g.sortedBeans() {
		check(b.name, "bean_")
		seen := map[string]string{}
		for _, f := range b.fields {
			n := g.fieldName(f.name)
			if !valid(n) {
				coded("codegen", "error.codegen.invalid_field_name", b.name+"."+f.name+" generates invalid identifier "+n)
			}
			if prev, ok := seen[n]; ok {
				coded("codegen", "error.codegen.field_name_conflict", b.name+" fields "+prev+" and "+f.name+" both generate "+n)
			}
			seen[n] = f.name
			if g.lang == "cs" && n == short(b.name) {
				coded("schema", "error.def.field.csharp_name_conflict", "C# member conflicts with enclosing type "+b.name)
			}
			if g.lang != "ts" || n != "type" {
				check(n, "field_")
			}
		}
	}
	for _, e := range g.enumerations() {
		check(e.name, "enum_")
		for _, v := range e.items {
			check(v["name"].(string), "enum_item_")
		}
	}
}
