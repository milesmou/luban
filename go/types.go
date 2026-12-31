package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

type dtype struct {
	validators []string
	pattern    *regexp.Regexp
	allowed    map[any]bool
	bounds     *interval
	refIndex   string
	resolving  bool
	kind       string
	nullable   bool
	attrs      map[string]string
	args       []*dtype
	target     *table
}

func (d *dtype) sep() string {
	if s := d.attrs["sep"]; s != "" {
		return s
	}
	if d.kind == "vec2" || d.kind == "vec3" {
		return ";"
	}
	return "|"
}

func (p *project) parseType(raw, space string) *dtype {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		coded("schema", "error.def.field.invalid_type", "Empty type")
	}
	lt := strings.IndexByte(raw, '<')
	hash := strings.IndexByte(raw, '#')
	var d *dtype
	if lt >= 0 && (hash < 0 || lt < hash) {
		base := strings.TrimSpace(raw[:lt])
		if base != "list" && base != "set" && base != "map" && base != "ref" {
			coded("schema", "error.def.field.invalid_type", "Unknown container type "+base)
		}
		depth, gt := 0, -1
		escaped := false
		for i := lt; i < len(raw); i++ {
			if escaped {
				escaped = false
				continue
			}
			switch raw[i] {
			case '\\':
				escaped = true
			case '<':
				depth++
			case '>':
				depth--
				if depth == 0 {
					gt = i
				}
			}
			if gt >= 0 {
				break
			}
		}
		if gt < 0 {
			coded("schema", "error.def.field.invalid_type", "Unclosed type "+raw)
		}
		inner := strings.TrimSpace(raw[lt+1 : gt])
		if inner == "" {
			coded("schema", "error.def.field.invalid_type", "Empty container element type in "+raw)
		}
		rest := strings.TrimSpace(raw[gt+1:])
		suffix, _, _ := strings.Cut(rest, "#")
		suffix = strings.TrimSpace(suffix)
		if suffix == "?" && base != "ref" {
			schemaErr("Nullable container is not supported: %s", raw)
		}
		if suffix != "" && suffix != "!" && suffix != "?" {
			coded("schema", "error.def.field.invalid_type", "Invalid type suffix "+raw)
		}
		d = &dtype{kind: base, attrs: tags("x" + rest)}
		if suffix == "!" {
			if _, dup := d.attrs["not-default"]; dup {
				coded("schema", "error.schema.duplicate_attr", "Duplicate attribute not-default")
			}
			d.attrs["not-default"] = "1"
		}
		if base == "ref" {
			if _, dup := d.attrs["ref"]; dup {
				coded("schema", "error.schema.duplicate_attr", "Duplicate attribute ref")
			}
			d.attrs["ref"] = inner
			d.nullable = suffix == "?"
		} else if base == "map" {
			colon := -1
			aDepth, bDepth := 0, 0
			esc := false
			for i := 0; i < len(inner); i++ {
				if esc {
					esc = false
					continue
				}
				switch inner[i] {
				case '\\':
					esc = true
				case '<':
					aDepth++
				case '>':
					aDepth--
				case '(', '[', '{':
					bDepth++
				case ')', ']', '}':
					bDepth--
				case ':':
					if aDepth == 0 && bDepth == 0 {
						colon = i
					}
				}
				if colon >= 0 {
					break
				}
			}
			if colon <= 0 || colon == len(inner)-1 {
				coded("schema", "error.def.field.invalid_type", "Expected map<K:V> in "+raw)
			}
			kType := p.parseType(inner[:colon], space)
			vType := p.parseType(inner[colon+1:], space)
			if len(kType.args) > 0 || kType.kind == "vec2" || kType.kind == "vec3" {
				coded("schema", "error.def.field.invalid_type", "Map key must be a scalar type in "+raw)
			}
			d.args = []*dtype{kType, vType}
		} else {
			d.args = []*dtype{p.parseType(inner, space)}
		}
		for _, a := range d.args {
			if a.nullable {
				schemaErr("Nullable container element")
			}
		}
	} else {
		name, _, _ := strings.Cut(raw, "#")
		name = strings.TrimSpace(name)
		d = &dtype{attrs: tags(raw), nullable: strings.HasSuffix(name, "?")}
		if strings.HasSuffix(name, "!") {
			if _, dup := d.attrs["not-default"]; dup {
				coded("schema", "error.schema.duplicate_attr", "Duplicate attribute not-default")
			}
			d.attrs["not-default"] = "1"
		}
		d.kind = strings.TrimRight(name, "?!")
		if len(name)-len(d.kind) > 1 {
			coded("schema", "error.def.field.invalid_type", "Invalid type suffix "+name)
		}
		switch d.kind {
		case "bool", "int", "long", "float", "double", "string", "datetime", "vec2", "vec3":
		default:
			coded("schema", "error.def.field.invalid_type", "Unknown type "+name)
		}
	}
	if target, ok := d.attrs["ref"]; ok {
		spec := strings.TrimSpace(strings.Trim(target, "{}()"))
		if strings.Contains(spec, ",") {
			coded("validation", "error.validator.ref.invalid", "Multiple ref targets are not supported: "+target)
		}
		name := strings.TrimSuffix(spec, "?")
		if index, n, hasIdx := strings.Cut(name, "@"); hasIdx {
			d.refIndex = index
			name = n
		}
		resolve := func(n string) *table {
			if t := p.byName[n]; t != nil {
				return t
			}
			return p.byName[join(ns(n), "Tb"+short(n))]
		}
		if !strings.Contains(name, ".") {
			d.target = resolve(join(space, name))
		}
		if d.target == nil {
			d.target = resolve(name)
		}
		if d.target == nil {
			coded("validation", "error.validator.ref.missing", "Reference table not found: "+name)
		}
	}
	return d
}
func (p *project) dependencies(t *table, d *dtype) {
	if d.target != nil {
		if p.active(t.groups) && !p.active(d.target.groups) {
			coded("validation", "error.validator.ref.not_exported", d.target.name+" is not exported")
		}
		t.deps = unique(t.deps, d.target.name)
	}
	for _, a := range d.args {
		p.dependencies(t, a)
	}
}

func compilePattern(s string) *regexp.Regexp {
	re, e := regexp.Compile(s)
	if e != nil {
		coded("validation", "error.validator.regex.invalid", fmt.Sprintf("Invalid regular expression %s: %s", s, e))
	}
	return re
}

func (d *dtype) checkDefinition(parentSeps []string) {
	d.compileValidators()
	if kv, explicit := d.attrs["kvsep"]; explicit {
		if d.kind != "map" || utf8.RuneCountInString(kv) != 1 {
			coded("schema", "error.schema.invalid_kvsep", "Expected one key separator on a map")
		}
		for _, parent := range parentSeps {
			if strings.Contains(parent, kv) {
				coded("schema", "error.schema.separator_conflict", "Map key separator conflicts with outer separator")
			}
		}
	}
	if len(d.args) > 0 || d.kind == "vec2" || d.kind == "vec3" {
		sep := d.sep()
		if d.kind == "map" && strings.ContainsAny(sep, d.keySeparators()) {
			coded("schema", "error.schema.separator_conflict", "Map entry and key separators conflict")
		}
		// Older nested vector tables may reserve semicolon for the parent.
		if (d.kind == "vec2" || d.kind == "vec3") && d.attrs["sep"] == "" && slices.ContainsFunc(parentSeps, func(s string) bool { return strings.Contains(s, ";") }) {
			sep = ":"
			d.attrs["sep"] = sep
		}
		for _, psep := range parentSeps {
			if strings.ContainsAny(sep, psep) {
				coded("schema", "error.schema.separator_conflict", fmt.Sprintf("Nested %s separator %q conflicts with outer separator %q", d.kind, sep, psep))
			}
		}
		if len(d.args) > 0 {
			parentSeps = append(slices.Clone(parentSeps), sep)
		}
	}
	if t := d.target; t != nil {
		f := d.referenceKey()
		key := f.name
		if d.kind != f.typ.kind {
			coded("validation", "error.validator.ref.type_mismatch_"+t.mode+"_key", d.kind+" cannot reference "+t.name+"."+key)
		}
	}
	for _, child := range d.args {
		child.checkDefinition(parentSeps)
	}
}
func (d *dtype) referenceKey() *field {
	invalid := func(code, detail string) { coded("validation", "error.validator."+code, detail) }
	t := d.target
	key := d.refIndex
	switch t.mode {
	case "map":
		if key != "" {
			invalid("ref.map_no_sub_index", t.name)
		}
		key = t.key
	case "list":
		if key == "" {
			invalid("ref.list_need_index", t.name)
		}
		if !slices.ContainsFunc(t.indexes, func(i tableIndex) bool { return i.name == key }) {
			invalid("ref.list_invalid_index", t.name+"."+key)
		}
	case "one":
		invalid("ref.singleton_unsupported", t.name)
	}
	f := t.field(key)
	if f == nil {
		invalid("ref.index_missing", t.name+"."+key)
	}

	return f
}

// Resolve only key types. Explicitly typed references can form cycles.
func (d *dtype) resolveRefs() {
	for _, child := range d.args {
		child.resolveRefs()
	}
	if d.kind != "ref" {
		return
	}
	if d.resolving {
		coded("schema", "error.schema.ref_cycle", "Cannot infer cyclic key type: "+d.attrs["ref"])
	}
	d.resolving = true
	key := d.referenceKey().typ
	key.resolveRefs()
	d.kind = key.kind
	d.resolving = false
}

func (d *dtype) keySeparators() string {
	if sep, ok := d.attrs["kvsep"]; ok {
		return sep
	}
	return "=:"
}
