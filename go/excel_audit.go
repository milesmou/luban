package main

import (
	"bufio"
	"encoding/csv"
	"io"
	"os"
	"regexp"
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
	issue := func(code string, row, col int, hint string) {
		if len(p.issues) > maxErrors {
			return
		}
		e := M{"category": "validation", "code": "error.excel." + code, "file": file, "message": hint, "hint": hint}
		if row > 0 {
			e["row"] = row
			e["column"] = col
		}
		p.issues = append(p.issues, e)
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
	r := csv.NewReader(in)
	r.FieldsPerRecord = -1
	r.ReuseRecord = true
	var types []string
	globalType := -1
	globalValue := -1
	for len(p.issues) <= maxErrors {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if parse, ok := err.(*csv.ParseError); ok {
			issue("invalid_csv", parse.Line, len(row)+1, "Check CSV quoting and comma delimiters.")
			return
		}
		check(err)
		line, _ := r.FieldPos(0)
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
		if marker == "##type" {
			types = append([]string(nil), row...)
		}
		for i, raw := range row {
			if !utf8.ValidString(raw) {
				issue("encoding", line, i+1, "Save as CSV UTF-8 with BOM.")
				return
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
				issue(code, line, i+1, hint)
			}
		}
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
