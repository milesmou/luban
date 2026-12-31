package main

import (
	"bufio"
	"encoding/csv"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	excelNumber = regexp.MustCompile("^[+-]?(?:[0-9]+(?:[.][0-9]*)?|[.][0-9]+)(?:[eE][+-]?[0-9]+)?$")
	excelDate   = regexp.MustCompile("^[0-9]{1,4}[-/][0-9]{1,2}(?:[-/][0-9]{1,4})?(?:[ T][0-9:]+)?$")
	excelTime   = regexp.MustCompile("^[+-]?[0-9]+:[0-9]+(?::[0-9]+)?(?:[.][0-9]+)?$")
	excelHeader = regexp.MustCompile("^##(?:var|type|list|global|group)(?:#.*)?[;\\t，]")
)

// This audit operates on original CSV cells, before any type conversion.
// It never evaluates formulas and checks comments and ignored columns too.
func (p *project) auditCSV(file, path string) {
	p.csvCount++
	type risk struct {
		code, field string
		column      int
	}
	groups := map[risk]M{}
	levels := map[string]int{}
	var header, types []string
	var globalField string
	issue := func(code string, row, col int, hint string) {
		field := at(header, col-1)
		if col <= 1 || strings.HasPrefix(field, "#") {
			field = ""
		}
		if globalField != "" {
			field = globalField
		}
		k := risk{code, field, col}
		e := groups[k]
		if e == nil {
			severity := "warning"
			switch code {
			case "precision", "formula":
				severity = "high"
			case "invalid_csv", "encoding", "delimiter", "extra_column":
				severity = "error"
			}
			if levels[severity] > maxErrors {
				return
			}
			levels[severity]++
			e = M{"category": "validation", "code": "error.excel." + code, "file": file, "severity": severity, "count": 0, "sampleRows": []int{}, "message": hint, "hint": hint}
			if row > 0 {
				e["row"], e["column"] = row, col
			}
			put(e, "field", field)
			groups[k] = e
			p.issues = append(p.issues, e)
		}
		e["count"] = e["count"].(int) + 1
		if sample := e["sampleRows"].([]int); row > 0 && len(sample) < 3 {
			e["sampleRows"] = append(sample, row)
		}
	}
	f, err := os.Open(path)
	check(err)
	defer f.Close()
	in := bufio.NewReader(f)
	if prefix, _ := in.Peek(3); string(prefix) == "\ufeff" {
		_, err = in.Discard(3)
		check(err)
	} else {
		issue("missing_bom", 0, 0, "Save as CSV UTF-8 with BOM for Excel.")
	}
	globalType, globalValue := -1, -1
	bad, column := walkCSV(in, false, func(r *csv.Reader, row []string, line int) bool {
		marker := at(row, 0)
		if excelHeader.MatchString(marker) || line == 1 && (len(row) == 1 && strings.HasPrefix(marker, "##") || strings.HasPrefix(strings.ToLower(marker), "sep=")) ||
			len(row) == 1 && strings.HasPrefix(marker, ";") {
			issue("delimiter", line, 1, "Use comma-separated columns without a sep= directive.")
		}
		if line == 1 && globalHeader(marker) {
			for i, v := range row {
				switch strings.TrimSpace(v) {
				case "##type":
					globalType = i
				case "":
					if globalValue < 0 {
						globalValue = i
					}
				}
			}
		}
		horizontal := marker == "##var" || marker == "##list" || strings.HasPrefix(marker, "##var#") || strings.HasPrefix(marker, "##list#")
		if horizontal || globalHeader(marker) {
			header = row
		}
		if marker == "##type" {
			types = row
		}
		if globalType >= 0 && line > 1 {
			globalField = marker
		}
		if len(header) > 0 && len(types) > 0 && (marker == "##type" || horizontal) {
			for i := 1; i < len(types); i++ {
				if at(types, i) != "" && at(header, i) == "" {
					issue("missing_header", line, i+1, "Add a field name or mark the column with #.")
				}
			}
		}
		if horizontal || marker == "##type" || globalHeader(marker) || globalType >= 0 {
			for i, v := range row {
				if globalType >= 0 && line > 1 && i != 0 && i != globalType {
					continue
				}
				if strings.TrimSpace(v) != v || strings.ContainsAny(v, "\u200b\u200c\u200d\u2060\ufeff\u00a0") {
					issue("header_whitespace", line, i+1, "Remove extra or invisible whitespace in the header.")
				}
			}
		}
		if len(header) > 0 && !strings.HasPrefix(marker, "#") {
			if globalType < 0 {
				for i := 1; i < min(len(row), len(header)); i++ {
					if at(header, i) == "" && at(types, i) == "" && row[i] != "" {
						issue("missing_header", line, i+1, "Name the column or mark it with #.")
					}
				}
			}
			if len(row) < len(header) {
				issue("short_row", line, len(row)+1, "Check missing cells and trailing commas.")
			}
			for i := len(header); i < len(row); i++ {
				if row[i] != "" {
					issue("extra_column", line, i+1, "Check for an unquoted comma or missing header.")
				}
			}
		}
		for i, raw := range row {
			if !utf8.ValidString(raw) {
				cellLine, _ := r.FieldPos(i)
				issue("encoding", cellLine, i+1, "Save as CSV UTF-8 with BOM.")
				return false
			}
			v := strings.TrimSpace(raw)
			if v == "" {
				continue
			}
			typ := ""
			if globalType >= 0 && i == globalValue {
				typ = at(row, globalType)
			} else if marker == "" {
				typ = at(types, i)
			}
			if code, hint := excelRisk(v, typ); code != "" {
				cellLine, _ := r.FieldPos(i)
				issue(code, cellLine, i+1, hint)
			}
		}
		return true
	})
	if bad != nil {
		issue("invalid_csv", bad.Line, column, "Check CSV quoting and comma delimiters.")
	}
	// Bound retained diagnostics without stopping before later high-risk cells.
	rank := map[string]int{"high": 0, "error": 1, "warning": 2}
	slices.SortStableFunc(p.issues, func(a, b M) int { return rank[a["severity"].(string)] - rank[b["severity"].(string)] })
	if len(p.issues) > maxErrors+1 {
		p.issues = p.issues[:maxErrors+1]
	}
}
func excelRisk(v, typ string) (string, string) {
	const text = "Import this column as Text before editing in Excel."
	if excelNumber.MatchString(v) {
		digits := strings.TrimLeft(v, "+-")
		if strings.ContainsAny(digits, "eE") {
			return "scientific", text
		}
		if len(digits) > 1 && digits[0] == '0' && digits[1] != '.' {
			return "leading_zero", text
		}
		if len(strings.TrimLeft(strings.ReplaceAll(digits, ".", ""), "0")) > 15 {
			return "precision", text
		}
		if strings.HasPrefix(typ, "string") {
			return "numeric_text", text
		}
		return "", ""
	}
	if strings.ContainsAny(v[:1], "=+-@") {
		// Negative vector components and numeric collections are plain data.
		if v[0] != '-' || !numericParts(v) {
			return "formula", "Review formula-like content and import as Text without evaluating it."
		}
	}
	if excelTime.MatchString(v) {
		return "time", "Use semicolons for vectors, key=value for maps, or import as Text."
	}
	if excelDate.MatchString(v) {
		return "date", text
	}
	if strings.HasPrefix(typ, "string") && (strings.EqualFold(v, "true") || strings.EqualFold(v, "false")) {
		return "boolean_text", text
	}
	return "", ""
}
func numericParts(v string) bool {
	parts := strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune(";:|=", r) })
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if !excelNumber.MatchString(part) {
			return false
		}
	}
	return true
}
func (p *project) excelReport() M {
	if len(p.issues) > 0 {
		e := M{"version": 1, "ok": false, "exitCode": 1, "csvFiles": p.csvCount, "errors": p.issues[:min(maxErrors, len(p.issues))]}
		if len(p.issues) > maxErrors {
			e["truncated"] = true
		}
		panic(e)
	}
	return M{"version": 1, "ok": true, "exitCode": 0, "csvFiles": p.csvCount, "errors": []M{}}
}
