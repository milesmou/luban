package main

import (
	"embed"
	"fmt"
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
func indexSuffix(index string) string {
	return pas(strings.ReplaceAll(index, "+", "_"))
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
	for _, t := range g.visibleTables {
		file := quote(t.out)
		files = append(files, file)
		typ := t.name
		if g.lang == "gd" || g.lang == "js" {
			typ = flatName(t.name)
		}
		tables = append(tables, M{"Type": typ, "Name": short(t.name), "Prop": camel(short(t.name)), "File": file})
	}
	name := g.manager
	if g.lang == "gd" {
		name = pas(strings.ReplaceAll(g.module, ".", "_")) + name
	}
	tmpl := g.lang + "-manager"
	if g.lang == "js" || g.lang == "ts" {
		tmpl = "script-manager"
	}
	g.render(tmpl, M{"TS": g.ts, "Tables": tables, "Manager": name, "Files": strings.Join(files, ", ")})
}
func (p *project) code(lang string) map[string][]byte {
	g := &generator{project: p, lang: lang, ts: lang == "ts"}
	seen := map[string]bool{}
	for _, t := range p.visibleTables {
		name := short(t.name)
		if seen[name] {
			panic(M{"code": "error.def.table.duplicate_name", "category": "schema", "message": "Duplicate table " + name})
		}
		seen[name] = true
	}
	g.checkNames()
	switch g.lang {
	case "cs":
		g.csharp()
		return map[string][]byte{"Schema.cs": g.take()}
	case "gd":
		g.godot()
	default:
		g.script()
	}
	return map[string][]byte{"schema." + g.lang: g.take()}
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
	case d.kind == "set":
		s = "Set<" + g.jsType(d.args[0]) + ">"
	case d.kind == "map":
		s = "Map<" + g.jsType(d.args[0]) + ", " + g.jsType(d.args[1]) + ">"
	case len(d.args) > 0:
		s = g.jsType(d.args[0]) + "[]"
	case d.kind == "string":
		if raw := d.attrs["set"]; raw != "" {
			var parts []string
			for _, item := range strings.Split(raw, "|") {
				parts = append(parts, quote(item))
			}
			s = "(" + strings.Join(parts, " | ") + ")"
		} else {
			s = "string"
		}
	case d.kind == "bool":
		s = "boolean"
	case d.kind == "vec2":
		s = "Vector2"
	case d.kind == "vec3":
		s = "Vector3"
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
	if d.kind == "long" || d.kind == "datetime" {
		kind = "LongAsNumber"
	}
	expr := "src.read" + kind + "()"
	if g.ts && d.kind == "string" && d.attrs["set"] != "" {
		expr += " as " + g.jsType(d)
	}
	return expr
}
func (g *generator) script() {
	g.render("script-buffer", M{"TS": g.ts})
	for _, t := range g.visibleTables {
		end := g.namespace(t.record)
		g.line("export class %s {", g.declaration(t.record))
		var init []string
		for _, f := range t.fields {
			if !g.active(f.groups) {
				continue
			}
			n := g.fieldName(f.name)
			d := f.typ
			if g.ts {
				g.line("  readonly %s: %s", n, g.jsType(d))
			}
			init = append(init, "this."+n+" = "+g.jsRead(d))
		}
		g.line("  constructor(src%s) {\n    %s\n  }\n}", g.ann("ByteBuf"), strings.Join(init, "\n    "))
		end()
	}
	for _, t := range g.visibleTables {
		end := g.namespace(t.name)
		g.jsTable(t)
		end()
	}
	g.managerCode()
}
func (g *generator) jsTable(t *table) {
	record := g.jsName(t.record)
	g.line("export class %s {", g.declaration(t.name))
	if g.ts {
		g.line("  private readonly rows: ReadonlyArray<%s>", record)
	}
	var init, methods []string
	init = append(init, "this.rows = Object.freeze(Array.from({length: src.readSize()}, () => new "+record+"(src)))")
	if t.mode == "one" {
		init = append(init, "if (this.rows.length !== 1) throw new Error('Expected one row')")
		g.line("  getData() { return this.rows[0] }")
		for _, f := range t.fields {
			if g.active(f.groups) {
				n := g.fieldName(f.name)
				g.line("  get %s() { return this.getData().%s }", n, n)
			}
		}
	} else {
		g.line("  getDataList() { return this.rows }")
	}
	indexes := t.indexes
	for i, index := range indexes {
		var params, keys, values []string
		typ := "string"
		for j, key := range index.fields {
			n := g.fieldName(key.name)
			v := fmt.Sprintf("k%d", j)
			typ = g.jsType(key.typ)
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
			fn += "By" + indexSuffix(index.name)
		}
		if g.ts {
			g.line("  private readonly %s = new Map<%s,%s>()", id, typ, record)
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
	g.line("  constructor(src%s) {\n    %s\n  }\n%s\n}", g.ann("ByteBuf"), strings.Join(init, "\n    "), strings.Join(methods, "\n"))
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
		if prefix == "" || prefix == "bean_" {
			if (g.lang == "gd" || g.lang == "js") && flatName(n) == "ByteBuf" ||
				g.lang == "cs" && ns(n) == "" && n == "ByteBuf" ||
				g.lang == "ts" && ns(n) == "" && (n == "ByteBuf" || n == "Vector2" || n == "Vector3") {
				coded("codegen", "error.codegen."+prefix+"preserved_keyword", n+" conflicts with built-in type")
			}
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
	check(g.manager, "")
	for _, t := range g.visibleTables {
		check(t.name, "")
		check(t.record, "bean_")
		if len(t.indexes) > 1 {
			methods := map[string]bool{}
			for _, idx := range t.indexes {
				name := indexSuffix(idx.name)
				if g.lang == "gd" {
					name = strings.ReplaceAll(idx.name, "+", "_")
				}
				if methods[name] {
					defer t.s.annotate(nil, "")
					coded("codegen", "error.codegen.index_name_conflict", "Duplicate generated index method in "+t.name+": "+name)
				}
				methods[name] = true
			}
		}
		seen := map[string]string{}
		for _, f := range t.fields {
			n := g.fieldName(f.name)
			if !valid(n) {
				coded("codegen", "error.codegen.invalid_field_name", t.record+"."+f.name+" generates invalid identifier "+n)
			}
			if prev, ok := seen[n]; ok {
				coded("codegen", "error.codegen.field_name_conflict", t.record+" fields "+prev+" and "+f.name+" both generate "+n)
			}
			seen[n] = f.name
			if g.lang == "cs" && n == short(t.record) {
				coded("schema", "error.def.field.csharp_name_conflict", "C# member conflicts with enclosing type "+t.record)
			}
			if g.lang != "ts" || n != "type" {
				check(n, "field_")
			}
		}
	}
}
