package main

import (
	"encoding/csv"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

type sheet struct {
	abs        string
	sheetIndex int
	file, name string
	rows       [][]string
	vertical   bool
	start      int
}

func (s *sheet) source() M { m := M{"file": s.file}; put(m, "sheet", s.name); return m }
func (s *sheet) input() string {
	if s.name != "" {
		return s.name + "@" + s.file
	}
	return s.file
}
func at(a []string, i int) string {
	if i < 0 || i >= len(a) {
		return ""
	}
	return strings.TrimSpace(a[i])
}
func (s *sheet) cell(i, j int) string {
	if i < 0 || i >= len(s.rows) {
		return ""
	}
	return at(s.rows[i], j)
}
func (p *project) scan() {
	if st, e := os.Stat(p.dir); e != nil || !st.IsDir() {
		coded("schema", "error.schema.file_not_exist", "Missing data directory "+p.dir)
	}
	check(filepath.WalkDir(p.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == p.dir {
			return nil
		}
		baseName := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
		isDef := !d.IsDir() && (baseName == "__beans__" || baseName == "__tables__" || baseName == "__enums__")
		if (strings.ContainsAny(d.Name()[:1], "._~") && !isDef) || d.Type()&fs.ModeSymlink != 0 {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		file, e := filepath.Rel(p.dir, path)
		check(e)
		file = filepath.ToSlash(file)
		abs, e := filepath.Abs(path)
		check(e)
		switch strings.ToLower(filepath.Ext(file)) {
		case ".csv":
			data, e := os.ReadFile(path)
			check(e)
			if !utf8.Valid(data) {
				fail("data", "%s is not valid UTF-8", file)
			}
			input := strings.TrimPrefix(string(data), "\ufeff")
			lines := strings.Split(input, "\n")
			r := csv.NewReader(strings.NewReader(input))
			r.FieldsPerRecord = -1
			s := &sheet{abs: abs, file: file}
			for {
				row, e := r.Read()
				if e != nil {
					if e == io.EOF {
						break
					}
					fail("data", "%s: %v", file, e)
				}
				for i := range row {
					line, col := r.FieldPos(i)
					if col > len(lines[line-1]) || lines[line-1][col-1] != '"' {
						row[i] = strings.TrimSpace(row[i])
					}
				}
				line, _ := r.FieldPos(0)
				for len(s.rows) < line-1 {
					s.rows = append(s.rows, nil)
				}
				s.rows = append(s.rows, row)
			}
			p.sheets[file] = s
		case ".xlsx":
			book, e := excelize.OpenFile(path)
			check(e)
			defer book.Close()
			props, e := book.GetWorkbookProps()
			check(e)
			mac := props.Date1904 != nil && *props.Date1904
			for index, name := range book.GetSheetList() {
				if strings.ContainsAny(name[:1], "._~#") {
					continue
				}
				rows, e := book.GetRows(name, excelize.Options{RawCellValue: true})
				check(e)
				s := &sheet{abs: abs, file: file, name: name, rows: rows, sheetIndex: index}
				if !strings.HasPrefix(s.cell(0, 0), "##") {
					continue
				}
				normalizeDates(book, name, rows, mac)
				merged, e := book.GetMergeCells(name)
				check(e)
				for _, v := range merged {
					x, y, _ := excelize.CellNameToCoordinates(v.GetStartAxis())
					end, _, _ := excelize.CellNameToCoordinates(v.GetEndAxis())
					if x < end && y <= len(rows) && strings.HasPrefix(s.cell(y-1, 0), "##var") {
						a := rows[y-1]
						for len(a) < end {
							a = append(a, "")
						}
						a[end-1] = a[x-1] + "]"
						a[x-1] = "[" + a[x-1]
						rows[y-1] = a
					}
				}
				p.sheets[s.input()] = s
			}
		}
		return nil
	}))
}

type field struct {
	tags                     map[string]string
	variants                 []string
	name, raw, comment, host string
	groups                   []string
	col, end                 int
	multi                    bool
	typ                      *dtype
}
type bean struct {
	name, parent, sep, comment string
	groups                     []string
	fields                     []*field
	src                        *sheet
	abstract                   bool
}

// A polymorphic field may hold any concrete descendant, never an abstract branch.
func (p *project) concreteSubtype(child, base *bean) bool {
	if child == nil || child.abstract {
		return false
	}
	for child.parent != "" {
		child = p.beans[child.parent]
		if child == base {
			return true
		}
	}
	return false
}

type enum struct {
	last          int64
	ids           map[int64]bool
	unique        bool
	groups        []string
	name, comment string
	flags         bool
	items         []M
	values        map[string]int64
	src           *sheet
}
type table struct {
	tags                          map[string]string
	inputs                        []*sheet
	defaultIndex                  bool
	variant                       string
	name, key, mode, out, comment string
	groups, deps                  []string
	b                             *bean
	s, src                        *sheet
	rows                          []M
	keys                          map[string]bool
}

func short(s string) string { i := strings.LastIndex(s, "."); return s[i+1:] }
func ns(s string) string    { return strings.TrimSuffix(strings.TrimSuffix(s, short(s)), ".") }
func join(n, s string) string {
	if s == "" {
		return n
	}
	if n == "" {
		return s
	}
	return n + "." + s
}
func put(m M, k, v string) {
	if v != "" {
		m[k] = v
	}
}
func tags(v string) map[string]string {
	attrs := map[string]string{}
	var buf strings.Builder
	escaped := false
	level := 0
	started := false
	flush := func() {
		if started {
			k, v, found := strings.Cut(buf.String(), "=")
			if !found {
				k, v, _ = strings.Cut(buf.String(), ":")
			}
			if k != "" {
				attrs[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
		buf.Reset()
		started = true
	}
	for _, ch := range v {
		if escaped {
			buf.WriteRune(ch)
			escaped = false
			continue
		}
		switch ch {
		case '\\':
			escaped = true
			continue
		case '(', '[', '{':
			level++
		case ')', ']', '}':
			level--
		case '#':
			if level == 0 {
				flush()
				continue
			}
		}
		buf.WriteRune(ch)
	}
	flush()
	return attrs
}
func (p *project) addBean(b *bean) {
	if p.beans[b.name] != nil || !qualified(strings.ReplaceAll(b.name, "-", "_")) {
		schemaErr("Duplicate or invalid bean %s", b.name)
	}
	p.order = append(p.order, b.name)
	p.beans[b.name] = b
}
func (s *sheet) layout() {
	if s.start > 0 {
		return
	}
	if strings.HasPrefix(s.cell(0, 0), "##column") {
		s.vertical = true
		var cols [][]string
		for i, r := range s.rows {
			for j, c := range r {
				for len(cols) <= j {
					cols = append(cols, make([]string, len(s.rows)))
				}
				cols[j][i] = c
			}
		}
		s.rows = cols
		s.rows[0][0] = strings.Replace(s.rows[0][0], "##column", "##var", 1)
	}
	for i := range s.rows {
		v := s.cell(i, 0)
		if !strings.HasPrefix(v, "##") {
			break
		}
		s.start = i + 1
	}
}
func (s *sheet) fields(host string, p *project) []*field {
	var fields []*field
	header := map[string]int{}
	for i := 0; i < s.start; i++ {
		k, _, _ := strings.Cut(strings.TrimPrefix(s.cell(i, 0), "##"), "#")
		if _, ok := header[k]; !ok {
			header[k] = i
		}
	}
	get := func(k string, j int) string {
		if i, ok := header[k]; ok {
			return s.cell(i, j)
		}
		return ""
	}
	for j := 1; j < len(s.rows[0]); j++ {
		name := s.cell(0, j)
		if name == "" || strings.HasPrefix(name, "#") {
			continue
		}
		if base, variant, ok := strings.Cut(name, "@"); ok {
			var origin *field
			for _, f := range fields {
				if f.name == base {
					origin = f
					break
				}
			}
			if origin == nil {
				schemaErr("Missing base field %s", base)
			}
			origin.variants = append(origin.variants, variant)
			if p.variant(host+"."+base) == variant {
				origin.col = j
				origin.end = j
			}
			continue
		}
		f := &field{col: j, end: j, raw: get("type", j), host: host, comment: get("", j), groups: split(get("group", j))}
		if strings.HasPrefix(name, "[") {
			name = name[1:]
			for f.end < len(s.rows[0]) && s.cell(0, f.end) != name+"]" {
				f.end++
			}
			if f.end >= len(s.rows[0]) {
				schemaErr("Unclosed group %s", name)
			}
			j = f.end
		}
		f.multi = strings.HasPrefix(name, "*")
		f.name = strings.TrimPrefix(name, "*")
		f.metadata()
		fields = append(fields, f)
	}
	for _, f := range fields {
		if v := p.variant(host + "." + f.name); len(f.variants) > 0 && v != "" && !slices.Contains(f.variants, v) {
			schemaErr("Unknown variant %s for %s", v, f.name)
		}
	}
	return fields
}
func (p *project) addTable(s, src *sheet, name, value, comment string, meta map[string]string, fromHeader bool) {
	if s == nil || len(s.rows) == 0 {
		schemaErr("Missing input for %s", name)
	}
	if !qualified(name) && !qualified(strings.ReplaceAll(name, "-", "_")) {
		schemaErr("Invalid table %s", name)
	}
	for _, t := range p.tables {
		if t.name == name {
			schemaErr("Duplicate table %s", name)
		}
	}
	s.layout()
	if !strings.HasPrefix(s.cell(0, 0), "##var") {
		schemaErr("Missing ##var in %s", s.file)
	}
	for k, v := range tags(s.cell(0, 0)) {
		if meta[k] == "" {
			meta[k] = v
		}
	}
	b := p.beans[value]
	if fromHeader {
		b = &bean{name: value, src: s, comment: comment, fields: s.fields(value, p)}
		p.addBean(b)
	} else if b == nil {
		schemaErr("Unknown bean %s", value)
	} else {
		for _, f := range b.fields {
			f.col = slices.Index(s.rows[0], f.name)
			f.end = f.col
		}
	}
	if len(b.fields) == 0 {
		schemaErr("No fields in %s", name)
	}
	t := &table{inputs: []*sheet{s}, defaultIndex: meta["index"] == "", name: name, s: s, src: src, b: b, key: meta["index"], mode: meta["mode"], comment: comment, out: meta["output"], groups: split(meta["group"]), keys: map[string]bool{}, deps: []string{}, rows: []M{}}
	if fromHeader {
		b.groups = t.groups
	}
	p.checkGroups(t.groups)
	if t.mode == "" {
		t.mode = "map"
	}
	t.mode = strings.ToLower(t.mode)
	if t.mode == "singleton" {
		t.mode = "one"
	}
	if t.mode == "one" && t.key != "" {
		coded("schema", "error.schema.singleton_index", "Singleton cannot have index")
	}
	switch t.mode {
	case "map":
		if t.key == "" {
			t.key = b.fields[0].name
		}
	case "list", "one":
	default:
		schemaErr("Unknown mode %s", t.mode)
	}
	if t.out == "" {
		t.out = strings.ToLower(strings.ReplaceAll(name, ".", "_"))
	}
	p.tables = append(p.tables, t)
}
func (p *project) schema() {
	var files []string
	defs := map[string][]*sheet{}
	for k, s := range p.sheets {
		base := strings.TrimSuffix(s.file, filepath.Ext(s.file))
		if strings.HasPrefix(base, "Defines/") {
			base = base[8:]
		}
		if base == "__beans__" || base == "__tables__" || base == "__enums__" {
			defs[base] = append(defs[base], s)
		} else {
			files = append(files, k)
		}
	}
	slices.SortFunc(files, func(a, b string) int { return compareSheets(p.sheets[a], p.sheets[b]) })
	for _, list := range defs {
		slices.SortFunc(list, compareSheets)
	}
	for _, s := range defs["__enums__"] {
		var e *enum
		for _, a := range s.enumRows() {
			if strings.HasPrefix(at(a, 0), "##") {
				continue
			}
			if n := at(a, 1); n != "" {
				if p.enums[n] != nil {
					schemaErr("Duplicate enum %s", n)
				}
				e = &enum{last: -1, unique: truth(at(a, 6)), ids: map[int64]bool{}, name: n, src: s, comment: at(a, 2), flags: truth(at(a, 3)), groups: split(at(a, 4)), values: map[string]int64{}}
				p.enums[n] = e
			}
			if n := at(a, 7); n != "" && e != nil {
				e.addItem(n, at(a, 8), at(a, 9), at(a, 10))
			}
		}
	}
	for _, s := range defs["__beans__"] {
		var b *bean
		for _, a := range s.beanRows() {
			if strings.HasPrefix(at(a, 0), "##") {
				continue
			}
			if n := at(a, 1); n != "" {
				b = &bean{name: n, src: s, parent: at(a, 2), sep: at(a, 4), comment: at(a, 6), groups: split(at(a, 8))}
				p.addBean(b)
			}
			if n := at(a, 9); n != "" && b != nil {
				b.fields = append(b.fields, &field{tags: attributes(at(a, 14)), variants: variantNames(at(a, 15)), name: n, raw: at(a, 11), host: b.name, groups: split(at(a, 12)), comment: at(a, 13)})
			}
		}
	}
	p.explicit(defs["__tables__"])
	csvPattern := compilePattern(p.x("tableImporter", "filePattern", "#([a-zA-Z0-9-._]+)(-.*)?$"))
	sheetPattern := compilePattern(p.x("tableImporter", "sheetPattern", "^([a-zA-Z0-9._]+)(-.*)?$"))
	for _, k := range files {
		s := p.sheets[k]
		pattern := sheetPattern
		raw := strings.TrimSpace(s.name)
		if raw == "" {
			pattern = csvPattern
			raw = strings.TrimSuffix(filepath.Base(s.file), filepath.Ext(s.file))
		}
		match, err := pattern.FindStringMatch(raw)
		check(err)
		if match == nil || match.GroupCount() < 2 {
			continue
		}
		n := match.GroupByNumber(1).String()
		c := ""
		if match.GroupCount() > 2 {
			c = strings.TrimSpace(strings.TrimLeft(match.GroupByNumber(2).String(), "-"))
		}
		namespace := strings.ReplaceAll(p.x("tableImporter", "tableNamespaceFormat", "{0}"), "{0}", ns(n))
		dir := filepath.ToSlash(filepath.Dir(s.file))
		if dir != "." {
			namespace = join(strings.ReplaceAll(dir, "/", "."), namespace)
		}
		fmtName := p.x("tableImporter", "tableNameFormat", "Tb{0}")
		v := short(n)
		if fmtName == "Tb{0}" && len(v) > 2 && strings.HasPrefix(v, "Tb") && v[2] >= 'A' && v[2] <= 'Z' {
			v = v[2:]
		}
		tb := strings.ReplaceAll(fmtName, "{0}", v)
		beanName := strings.ReplaceAll(p.x("tableImporter", "valueTypeNameFormat", "{0}"), "{0}", v)
		p.addTable(s, s, join(namespace, tb), join(namespace, beanName), c, map[string]string{}, true)
	}
	done := map[string]bool{}
	var initBean func(*bean)
	initBean = func(b *bean) {
		if v, ok := done[b.name]; ok {
			if !v {
				schemaErr("Inheritance cycle %s", b.name)
			}
			return
		}
		done[b.name] = false
		if b.parent != "" {
			parent := p.beans[b.parent]
			if parent == nil {
				schemaErr("Missing parent %s", b.parent)
			}
			initBean(parent)
			parent.abstract = true
			b.fields = append(slices.Clone(parent.fields), b.fields...)
		}
		seen := map[string]bool{}
		for _, f := range b.fields {
			p.checkGroups(f.groups)
			if pas(f.name) == short(b.name) {
				coded("schema", "error.def.field.csharp_name_conflict", "C# member conflicts with enclosing type "+b.name)
			}
			if seen[f.name] {
				coded("schema", "error.def.field.duplicate", "Duplicate field "+b.name+"."+f.name)
			}
			if !valid(f.name) {
				schemaErr("Duplicate or invalid field %s.%s", b.name, f.name)
			}
			seen[f.name] = true
			if f.raw == "" {
				coded("schema", "error.schema.title_type_missing", "Missing type for "+f.name)
			}
			if f.typ == nil {
				f.typ = p.compileField(b, f)
			}
		}
		done[b.name] = true
	}
	for _, name := range p.order {
		initBean(p.beans[name])
	}
	for _, name := range p.order {
		for _, f := range p.beans[name].fields {
			f.typ.checkDefinition()
		}
	}
	for _, t := range p.tables {
		for _, key := range strings.FieldsFunc(t.key, func(r rune) bool { return r == '+' || r == ',' || r == '|' }) {
			f := t.b.field(key)
			code := ""
			switch {
			case f == nil:
				code = "index_not_exist"
			case p.active(t.groups) && !p.active(f.groups):
				code = "index_not_exported"
				if t.defaultIndex {
					code = "default_index_not_exported"
				}
			case f.typ.nullable:
				code = "index_nullable"
			case f.typ.kind == "datetime" || len(f.typ.args) > 0 || f.typ.b != nil:
				code = "index_invalid_type"
			}
			if code != "" {
				coded("schema", "error.def.table."+code, "Invalid index "+t.name+"."+key)
			}
		}
		p.dependencies(t, t.b, map[string]bool{})
		slices.Sort(t.deps)
	}
}
func (b *bean) field(name string) *field {
	for _, f := range b.fields {
		if f.name == name {
			return f
		}
	}
	return nil
}
func (p *project) find(name string) *table {
	var match []*table
	var names []string
	qualified := join(ns(name), "Tb"+short(name))
	for _, t := range p.visible() {
		if name == t.name {
			return t
		}
		if name == short(t.name) || t.name == qualified || qualified == short(t.name) {
			match = append(match, t)
			names = append(names, t.name)
		}
	}
	if len(match) != 1 {
		cli("Unknown or ambiguous table %s: %s", name, strings.Join(names, ", "))
	}
	return match[0]
}

func (s *sheet) value(r, c int) string {
	if r < 0 || r >= len(s.rows) || c < 0 || c >= len(s.rows[r]) {
		return ""
	}
	return s.rows[r][c]
}

func (p *project) compileField(b *bean, f *field) *dtype {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(M); ok && e["code"] == "error.def.field.invalid_type" {
				detail := M{"category": "runtime", "message": e["message"]}
				e["file"] = b.src.file
				e["message"] = "Invalid field type " + b.name + "." + f.name + ": " + f.raw
				e["args"] = []string{b.name, f.name, f.raw}
				panic(M{"version": 1, "ok": false, "exitCode": 1, "errors": []M{e, detail}})
			}
			panic(r)
		}
	}()
	return p.parseType(f.raw, ns(f.host))
}
