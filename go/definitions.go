package main

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Definition columns are named. Reorder them once so absent optional columns
// and different layouts of the same schema work for both CSV and Excel.
func (s *sheet) definitionRows(layout string) [][]string {
	names := strings.Fields(layout)
	columns := map[string]int{}
	nested := false
	var rows [][]string
	for _, row := range s.rows {
		if strings.HasPrefix(at(row, 0), "##var") {
			for i := 1; i < len(row); i++ {
				if k := at(row, i); valid(k) {
					if nested && (k == "comment" || k == "tags" || k == "alias" || k == "group") {
						k += "_item"
					}
					columns[k] = i
				}
			}
			nested = true
			continue
		}
		if strings.HasPrefix(at(row, 0), "##") {
			continue
		}
		values := make([]string, len(names)+1)
		for i, n := range names {
			if col, ok := columns[n]; ok {
				values[i+1] = at(row, col)
			}
		}
		rows = append(rows, values)
	}
	return rows
}
func (s *sheet) beanRows() [][]string {
	return s.definitionRows("full_name parent valueType sep alias comment tags group name alias_item type group_item comment_item tags_item variants")
}
func (s *sheet) enumRows() [][]string {
	return s.definitionRows("full_name comment flags group tags unique name alias_item value comment_item tags_item")
}
func variantNames(s string) []string {
	var out []string
	for _, name := range strings.FieldsFunc(s, func(c rune) bool { return c == ',' || c == ';' }) {
		if v := strings.TrimSpace(name); v != "" {
			out = append(out, v)
		}
	}
	return out
}
func (p *project) variant(keys ...string) string {
	for _, k := range keys {
		if v, ok := p.variants[k]; ok {
			return v
		}
	}
	return p.variants["default"]
}

type declaration struct {
	src  *sheet
	cols []string
}

func (p *project) explicit(defs []*sheet) {
	grouped := map[string]map[string]declaration{}
	var order []string
	for _, src := range defs {
		for _, r := range src.definitionRows("full_name value_type index mode group comment read_schema_from_file input output tags variant") {
			name := at(r, 1)
			if name == "" {
				continue
			}
			if grouped[name] == nil {
				grouped[name] = map[string]declaration{}
				order = append(order, name)
			}
			variants := variantNames(at(r, 11))
			if len(variants) == 0 {
				variants = []string{""}
			}
			for _, v := range variants {
				if _, ok := grouped[name][v]; ok {
					code := "variant_duplicate"
					if v == "" {
						code = "variant_fallback_duplicate"
					}
					coded("schema", "error.def.table."+code, "Duplicate variant "+name+" "+v)
				}
				grouped[name][v] = declaration{src, r}
				if v != "" {
					p.addVariant(name, v)
					p.addVariant(short(name), v)
				}
			}
		}
	}
	for _, name := range order {
		choices := grouped[name]
		v := p.variant(name, short(name))
		if _, ok := choices[v]; !ok {
			if _, fallback := choices[""]; !fallback {
				code := "variant_not_in_list"
				if v == "" {
					code = "variant_not_set"
				}
				coded("schema", "error.def.table."+code, "No matching variant for "+name+" "+v)
			}
			v = ""
		}
		decl := choices[v]
		r := decl.cols
		var inputs []*sheet
		for _, arg := range strings.Split(at(r, 8), ",") {
			file := strings.TrimSpace(filepath.ToSlash(arg))
			if file == "" {
				continue
			}
			// Resolve an explicitly named file only from the safe directory walk.
			_, path, qualified := strings.Cut(file, "@")
			if !qualified {
				path = file
			}
			if abs, ok := p.hidden[path]; ok {
				p.readInput(path, abs, false)
				delete(p.hidden, path)
			}
			if s := p.sheets[file]; s != nil {
				inputs = append(inputs, s)
				continue
			}
			var found []*sheet
			for _, s := range p.sheets {
				if s.file == file || strings.HasPrefix(s.file, strings.TrimSuffix(file, "/")+"/") {
					found = append(found, s)
				}
			}
			if len(found) == 0 {
				coded("schema", "error.schema.input_not_found", "Missing table input "+file)
			}
			slices.SortFunc(found, compareSheets)
			inputs = append(inputs, found...)
		}
		if len(inputs) == 0 {
			schemaErr("No input for %s", name)
		}
		key, mode := at(r, 3), at(r, 4)
		if strings.ContainsAny(key, ",+") {
			if mode == "" {
				mode = "list"
			} else if mode == "map" {
				coded("schema", "error.schema.map_multi_index", "Multiple map keys: "+key)
			}
		}
		if mode == "single" {
			mode = "one"
		}
		p.addTable(inputs[0], decl.src, name, at(r, 2), at(r, 6), map[string]string{"index": key, "mode": mode, "group": at(r, 5), "output": at(r, 9)}, truth(at(r, 7)))
		t := p.tables[len(p.tables)-1]
		t.variant = v
		t.inputs = inputs
		for _, input := range inputs {
			input.declared = true
		}
		t.tags = attributes(at(r, 10))
		for _, s := range inputs[1:] {
			s.layout()
		}
	}
}
func compareSheets(a, b *sheet) int {
	if n := strings.Compare(a.file, b.file); n != 0 {
		return n
	}
	return a.sheetIndex - b.sheetIndex
}
func truth(v string) bool {
	switch strings.ToLower(v) {
	case "true", "y", "yes", "1":
		return true
	}
	return false
}
func (t *table) inputFiles() []string {
	var names []string
	for _, s := range t.inputs {
		names = append(names, s.input())
	}
	return names
}
func (t *table) summary() M {
	m := M{"name": t.name, "key": t.key}
	if len(t.inputs) == 1 {
		m["file"] = t.s.input()
	} else {
		m["files"] = t.inputFiles()
	}
	return m
}
func attributes(s string) map[string]string {
	if s == "" {
		return nil
	}
	return tags("#" + s)
}
func (f *field) metadata() {
	parts := strings.Split(f.raw, "&")
	f.raw = strings.TrimSpace(parts[0])
	for _, part := range parts[1:] {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			schemaErr("Invalid field attribute %s", part)
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "group":
			if len(f.groups) == 0 {
				f.groups = split(v)
			}
		case "comment":
			f.comment = v
		case "tags":
			f.tags = attributes(v)
		default:
			coded("schema", "error.schema.invalid_title_attr", "Invalid field attribute "+k)
		}
	}
}
func (e *enum) addItem(n, alias, value, comment string) {
	if !valid(n) {
		schemaErr("Invalid enum item %s", n)
	}
	v := e.last + 1
	var err error
	switch {
	case value == "":
	case strings.HasPrefix(value, "0x"):
		var u uint64
		u, err = strconv.ParseUint(value[2:], 16, 32)
		v = int64(int32(u))
	default:
		v, err = strconv.ParseInt(value, 10, 32)
	}
	if err != nil && e.flags {
		v = 0
		for _, part := range strings.Split(value, "|") {
			x, ok := e.values[strings.TrimSpace(part)]
			if !ok {
				schemaErr("Invalid enum value %s", value)
			}
			v |= x
		}
	} else if err != nil {
		coded("schema", "error.def.enum.invalid_item_value", "Invalid enum value "+value)
	} else {
		e.last = v
	}
	if _, ok := e.values[n]; ok {
		coded("schema", "error.def.enum.duplicate_item", "Duplicate enum item "+n)
	}
	if e.unique && e.ids[v] {
		coded("schema", "error.def.enum.duplicate_value", "Duplicate enum value "+value)
	}
	e.values[n] = v
	e.ids[v] = true
	if alias != "" {
		if _, ok := e.values[alias]; ok {
			coded("schema", "error.def.enum.duplicate_alias", "Duplicate alias "+alias)
		}
		e.values[alias] = v
	}
	item := M{"name": n, "value": v}
	put(item, "alias", alias)
	put(item, "comment", comment)
	e.items = append(e.items, item)
}
