package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type sheet struct {
	abs        string
	sheetIndex int
	file, name string
	rows       [][]string
	vertical   bool
	mode       string
	varRow     int
	start      int
	deferred   bool
	format     *plan
}

func (s *sheet) source() M { m := M{"file": s.file}; put(m, "sheet", s.name); return m }
func (s *sheet) input() string {
	if s.name != "" {
		return s.name + "@" + s.file
	}
	return s.file
}
func compareSheets(a, b *sheet) int {
	if n := strings.Compare(a.file, b.file); n != 0 {
		return n
	}
	return a.sheetIndex - b.sheetIndex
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
func (s *sheet) value(r, c int) string {
	if r < 0 || r >= len(s.rows) || c < 0 || c >= len(s.rows[r]) {
		return ""
	}
	return s.rows[r][c]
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
		ext := strings.ToLower(filepath.Ext(d.Name()))
		baseName := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
		if !d.IsDir() && (ext == ".csv" || ext == ".xlsx") && (baseName == "__beans__" || baseName == "__tables__" || baseName == "__enums__") {
			file, e := filepath.Rel(p.dir, path)
			check(e)
			coded("schema", "error.schema.unsupported_definition_file", "Schema definition file is not supported: "+filepath.ToSlash(file))
		}
		if strings.ContainsAny(d.Name()[:1], "._~") || d.Type()&fs.ModeSymlink != 0 {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if strings.EqualFold(d.Name(), "node_modules") {
				return fs.SkipDir
			}
			return nil
		}
		if !sourceName(d.Name()) {
			return nil
		}
		file, e := filepath.Rel(p.dir, path)
		check(e)
		file = filepath.ToSlash(file)
		abs, e := filepath.Abs(path)
		check(e)
		p.readInput(file, abs)
		return nil
	}))
}
func (p *project) readInput(file, abs string) {
	if p.action == "excel" {
		if strings.EqualFold(filepath.Ext(file), ".csv") {
			p.auditCSV(file, abs)
		}
		return
	}
	headersOnly := p.action != "" && p.action != "format"
	switch strings.ToLower(filepath.Ext(file)) {
	case ".csv":
		s := &sheet{abs: abs, file: file}
		if p.action == "format" {
			s.prepareFormat()
		} else {
			s.rows, s.deferred = csvRows(abs, file)
		}
		p.sheets[file] = s
	case ".xlsx":
		ob := openExcel(abs)
		defer ob.close()
		for index, name := range ob.file.GetSheetList() {
			if strings.ContainsAny(name[:1], "._~#") {
				continue
			}
			rows, deferred := excelRows(ob, name, headersOnly)
			s := &sheet{abs: abs, file: file, name: name, rows: rows, sheetIndex: index, deferred: deferred}
			if !strings.HasPrefix(s.cell(0, 0), "##") {
				continue
			}
			p.sheets[s.input()] = s
		}
	}
}

type field struct {
	name, raw, comment, path string
	groups                   []string
	col                      int
	typ                      *dtype
}
type table struct {
	indexes                      []tableIndex
	byField                      map[string]*field
	sources                      []*table
	defaultIndex                 bool
	name, record, key, mode, out string
	groups, deps                 []string
	fields                       []*field
	s                            *sheet
	business                     string
	bin                          buffer
	count                        int
	keys                         map[string]bool
	complete, invalidIndex       bool
}

func (t *table) summary() M {
	return M{"name": t.business, "key": t.key, "file": t.s.input()}
}
func (t *table) field(name string) *field { return t.byField[name] }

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
			k, v, _ := strings.Cut(buf.String(), "=")
			if k != "" {
				k = strings.TrimSpace(k)
				if k == "ref" || k == "not-default" || k == "kvsep" {
					coded("schema", "error.schema.invalid_attribute", "Invalid attribute "+k)
				}
				if _, exists := attrs[k]; exists {
					coded("schema", "error.schema.duplicate_attr", "Duplicate attribute "+k)
				}
				attrs[k] = strings.TrimSpace(v)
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
func (s *sheet) layout() {
	if s.start > 0 {
		return
	}
	v0 := s.cell(0, 0)
	if strings.HasPrefix(v0, "##column") || v0 == "##var#column" || strings.HasPrefix(v0, "##var#column#") {
		schemaErr("Unsupported vertical header %s in %s", v0, s.file)
	}
	if globalHeader(v0) {
		if s.name == "" {
			for i, row := range s.rows {
				if !strings.HasPrefix(at(row, 0), "#") {
					checkWidth(s.file, row, i, len(s.rows[0]))
				}
			}
		}
		s.vertical = true
		s.mode = "one"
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
	}
	s.varRow = -1
	for i := range s.rows {
		v := s.cell(i, 0)
		if s.varRow < 0 {
			switch {
			case v == "##var" || strings.HasPrefix(v, "##var#"):
				s.varRow = i
				s.mode = "map"
			case v == "##list" || strings.HasPrefix(v, "##list#"):
				s.varRow = i
				s.mode = "list"
			case s.vertical && (v == "##global" || strings.HasPrefix(v, "##global#")):
				s.varRow = i
			}
		}
		if !strings.HasPrefix(v, "##") {
			break
		}
		s.start = i + 1
	}
	if s.varRow < 0 {
		schemaErr("Missing ##var, ##list or ##global in %s", s.file)
	}
}
func (s *sheet) fields() []*field {
	var fields []*field
	header := map[string]int{}
	badRow, badCol := 0, 0
	defer func() {
		if r := recover(); r != nil {
			s.addLocation(r, badRow, badCol, nil)
			panic(r)
		}
	}()
	for i := 0; i < s.start; i++ {
		badRow = i
		if s.name == "" && !s.vertical {
			checkWidth(s.file, s.rows[i], i, len(s.rows[s.varRow]))
		}
		if i == s.varRow {
			continue
		}
		cell := s.cell(i, 0)
		switch cell {
		case "##type", "##group":
			k := strings.TrimPrefix(cell, "##")
			if _, dup := header[k]; dup {
				coded("schema", "error.schema.invalid_header_row", "Duplicate header row "+cell+" in "+s.file)
			}
			header[k] = i
		case "##":
			if _, ok := header[""]; !ok {
				header[""] = i
			}
		default:
			coded("schema", "error.schema.invalid_header_row", "Invalid header row "+cell+" in "+s.file)
		}
	}
	get := func(k string, j int) string {
		if i, ok := header[k]; ok {
			return s.cell(i, j)
		}
		return ""
	}
	for j := 1; j < len(s.rows[s.varRow]); j++ {
		badRow, badCol = s.varRow, j
		name := s.cell(s.varRow, j)
		if name == "" && s.name == "" {
			for i := 0; i < s.start; i++ {
				if s.cell(i, j) != "" {
					coded("schema", "error.schema.missing_header", "Empty field name above a non-empty cell")
				}
			}
		}
		if name == "" || strings.HasPrefix(name, "#") {
			continue
		}
		if strings.Contains(name, "@") {
			schemaErr("Field variants are not supported: %s", name)
		}
		if strings.HasPrefix(name, "[") || strings.HasPrefix(name, "*") {
			schemaErr("Multi-column or multi-row field syntax is not supported: %s", name)
		}
		fields = append(fields, &field{col: j, name: name, raw: get("type", j), comment: get("", j), groups: split(get("group", j))})
	}
	return fields
}
func (p *project) addTable(s *sheet, business string) {
	name := join(ns(business), "Tb"+short(business))
	record := join(ns(business), "T"+short(business))
	if s == nil || len(s.rows) == 0 {
		schemaErr("Missing input for %s", name)
	}
	defer s.annotate(nil, "")
	if !qualified(business) {
		coded("schema", "error.schema.invalid_table_name", "Invalid table name "+business)
	}
	if p.byName[business] != nil {
		schemaErr("Duplicate table %s", name)
	}
	s.layout()
	meta := tags(strings.TrimPrefix(s.cell(s.varRow, 0), "##"))
	for k := range meta {
		switch k {
		case "group", "index":
		default:
			coded("schema", "error.schema.invalid_header_attr", "Invalid table header attribute "+k)
		}
	}
	fields := s.fields()
	if len(fields) == 0 {
		schemaErr("No fields in %s", name)
	}
	t := &table{
		defaultIndex: meta["index"] == "",
		name:         name,
		record:       record,
		key:          meta["index"],
		mode:         s.mode,
		out:          strings.ToLower(strings.ReplaceAll(name, ".", "_")),

		groups: split(meta["group"]),
		fields: fields,
		s:      s,
		keys:   map[string]bool{},
		deps:   []string{},
	}
	p.checkGroups(t.groups)
	if t.mode == "one" && t.key != "" {
		coded("schema", "error.schema.singleton_index", "Singleton cannot have index")
	}
	if t.mode == "map" {
		if strings.ContainsAny(t.key, ",|+") {
			coded("schema", "error.schema.map_multi_index", "Multiple map keys: "+t.key)
		}
		if t.key == "" {
			t.key = fields[0].name
		}
	}
	if raw, ok := meta["index"]; ok && raw == "" {
		coded("schema", "error.schema.invalid_index", "Empty index")
	}
	t.business = business
	p.byName[business] = t
	p.tables = append(p.tables, t)
}
func (p *project) schema() {
	p.byName = make(map[string]*table, len(p.sheets))
	files := make([]string, 0, len(p.sheets))
	for k := range p.sheets {
		files = append(files, k)
	}
	slices.SortFunc(files, func(a, b string) int { return compareSheets(p.sheets[a], p.sheets[b]) })

	for _, k := range files {
		s := p.sheets[k]
		n := s.name
		if n == "" {
			n = strings.TrimSuffix(filepath.Base(s.file), filepath.Ext(s.file))
		}
		if !qualified(n) {
			panic(M{"category": "schema", "code": "error.schema.invalid_table_name", "file": s.file, "sheet": s.name, "value": n, "message": "Invalid table name " + n})
		}
		namespace := ns(n)
		dir := filepath.ToSlash(filepath.Dir(s.file))
		if dir != "." {
			namespace = join(strings.ReplaceAll(dir, "/", "."), namespace)
		}
		v := short(n)
		p.addTable(s, join(namespace, v))
	}
	for _, t := range p.tables {
		t.byField = make(map[string]*field, len(t.fields))
		if p.active(t.groups) {
			p.visibleTables = append(p.visibleTables, t)
		}
		for _, f := range t.fields {
			f.path = t.record + "." + f.name
			p.compileField(t, f)
		}
		p.compileIndexes(t)
	}
	for _, t := range p.tables {
		for _, f := range t.fields {
			func() {
				defer t.s.annotate(f, "##type")
				f.typ.resolveRefs()
				f.typ.checkDefinition(nil)
				if p.active(f.groups) {
					p.dependencies(t, f.typ)
				}
			}()
		}
		slices.Sort(t.deps)
		if p.active(t.groups) {
			for _, name := range t.deps {
				target := p.byName[name]
				target.sources = append(target.sources, t)
			}
		}
	}
}

type tableIndex struct {
	name   string
	fields []*field
}

// Parse once so validation, generated methods and record indexing agree.
func (p *project) compileIndexes(t *table) {
	if t.key == "" {
		return
	}
	defer t.s.annotate(nil, "")
	seen := map[string]bool{}
	for _, name := range strings.Split(t.key, "|") {
		idx := tableIndex{name: name}
		keys := map[string]bool{}
		for _, key := range strings.Split(name, "+") {
			if key == "" || keys[key] || seen[name] {
				coded("schema", "error.schema.invalid_index", "Empty or repeated index component in "+t.key)
			}
			keys[key] = true
			f := t.field(key)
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
			case f.typ.kind == "datetime" || f.typ.kind == "vec2" || f.typ.kind == "vec3" || len(f.typ.args) > 0:
				code = "index_invalid_type"
			}
			if code != "" {
				coded("schema", "error.def.table."+code, "Invalid index "+t.name+"."+key)
			}
			idx.fields = append(idx.fields, f)
		}
		seen[name] = true
		t.indexes = append(t.indexes, idx)
	}
}
func (p *project) resolve(name, space string, query bool) *table {
	visible := func(t *table) bool { return t != nil && (!query || p.active(t.groups)) }
	if !strings.Contains(name, ".") && space != "" {
		if t := p.byName[join(space, name)]; visible(t) {
			return t
		}
	}
	if t := p.byName[name]; visible(t) {
		return t
	}
	var found *table
	var names []string
	for _, t := range p.tables {
		if visible(t) && short(t.business) == name {
			found = t
			names = append(names, t.business)
		}
	}
	if len(names) > 1 {
		cat := "schema"
		if query {
			cat = "cli"
		}
		panic(M{"category": cat, "code": "error." + cat + ".ambiguous_table", "table": name, "candidates": names, "message": "Ambiguous table " + name})
	}
	return found
}
func (p *project) find(name string) *table {
	t := p.resolve(name, "", true)
	if t == nil {
		unknown("table", name)
	}
	return t
}
func (p *project) compileField(t *table, f *field) {
	header := "##group"
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(M); ok && e["code"] == "error.def.field.invalid_type" {
				e["args"] = []string{t.record, f.name, f.raw}
			}
			t.s.annotateField(r, f, header)
			panic(r)
		}
	}()
	p.checkGroups(f.groups)
	header = ""
	if t.byField[f.name] != nil {
		coded("schema", "error.def.field.duplicate", "Duplicate field "+f.path)
	}
	if !valid(f.name) {
		schemaErr("Duplicate or invalid field %s", f.path)
	}
	t.byField[f.name] = f
	header = "##type"
	if f.raw == "" {
		coded("schema", "error.schema.title_type_missing", "Missing type for "+f.name)
	}
	f.typ = p.parseType(f.raw, ns(t.record))
}
