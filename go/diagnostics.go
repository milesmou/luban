package main

import "strings"

const maxErrors = 50

// Recover only localized input errors. Schema and internal failures must abort.
func (p *project) capture(fn func()) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			e, yes := r.(M)
			if !yes || e["category"] != "data" && e["category"] != "validation" {
				panic(r)
			}
			if p.issueIndex == nil {
				p.issueIndex = map[string]M{}
			}
			key := string(encode([]any{e["file"], e["sheet"], e["field"], e["column"], e["code"]}))
			if group := p.issueIndex[key]; group != nil {
				group["count"] = group["count"].(int) + 1
				if rows := group["sampleRows"].([]any); len(rows) < 3 && e["row"] != nil {
					group["sampleRows"] = append(rows, e["row"])
				}
				return
			}
			e["count"] = 1
			e["sampleRows"] = []any{}
			if e["row"] != nil {
				e["sampleRows"] = []any{e["row"]}
			}
			p.issueIndex[key] = e
			if len(p.issues) == maxErrors {
				panic(M{"version": 1, "ok": false, "exitCode": 1, "errors": p.issues, "truncated": true})
			}
			p.issues = append(p.issues, e)
		}
	}()
	fn()
	return true
}
func (d *dtype) explain(e M, code string) {
	e["expectedType"] = d.kind
	hint := "Use a value of type " + d.kind
	switch code {
	case "duplicate_key":
		hint = "Use a unique key"
	case "map":
		e["expected"] = "key=value"
		hint = "Provide non-empty map keys and values"
	case "number":
		hint = "Use a finite numeric value"
	case "ref":
		e["expected"] = d.attrs[code]
		hint = "Use an existing key in the referenced table"
	case "range", "size", "regex", "not-default":
		e["expected"] = d.attrs[code]
		hint = "Check the " + code + " constraint"
	case "set":
		e["expected"] = strings.Split(d.attrs[code], "|")
		hint = "Use one of the allowed values"
	case "parse_failed":
		switch d.kind {
		case "int", "long":
			hint = "Enter an integer within the supported range"
		case "datetime":
			hint = "Use yyyy-M-d or yyyy-M-d HH:mm:ss (UTC+8)"
		case "bool":
			hint = "Use true or false"
		case "vec2":
			hint = "Use x;y (two numbers)"
		case "vec3":
			hint = "Use x;y;z (three numbers)"
		}
	}
	e["hint"] = hint
}

// Add source coordinates at the schema boundary, including transposed globals.
func (s *sheet) annotate(f *field, header string) {
	if r := recover(); r != nil {
		s.annotateField(r, f, header)
		panic(r)
	}
}
func (s *sheet) annotateField(r any, f *field, header string) {
	row, col := max(s.varRow, 0), 0
	if f != nil {
		col = f.col
	}
	if header != "" {
		for i := 0; i < s.start; i++ {
			if s.cell(i, 0) == header {
				row = i
				break
			}
		}
	}
	s.addLocation(r, row, col, f)
}
func (s *sheet) addLocation(r any, row, col int, f *field) {
	e, ok := r.(M)
	if !ok || e["row"] != nil {
		return
	}
	e["file"] = s.file
	put(e, "sheet", s.name)
	e["value"] = s.value(row, col)
	if f != nil {
		e["field"] = f.name
		e["fieldPath"] = f.path
		e["rawType"] = f.raw
	}
	if s.vertical {
		row, col = col, row
	}
	e["row"], e["column"] = row+1, col+1
}
