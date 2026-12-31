package main

import (
	"bufio"
	"encoding/csv"
	"io"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

func globalHeader(s string) bool {
	return s == "##global" || strings.HasPrefix(s, "##global#")
}

// For horizontal tables, inspect only the header records on the first pass.
// Global vertical tables and global definitions carry schema in their data rows.
func csvHeader(path string) ([]byte, bool) {
	f, e := os.Open(path)
	check(e)
	defer f.Close()
	reader := bufio.NewReader(f)
	var header []byte
	quoted := false
	for {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			check(err)
		}
		if line == "" {
			return header, false
		}
		if !quoted {
			start := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
			start = strings.TrimSpace(strings.TrimPrefix(start, "\""))
			if len(header) == 0 && globalHeader(strings.TrimSuffix(strings.SplitN(start, ",", 2)[0], "\"")) {
				return nil, false
			}
			if !strings.HasPrefix(start, "##") {
				return header, true
			}
		}
		header = append(header, line...)
		if strings.Count(line, "\"")%2 != 0 {
			quoted = !quoted
		}
	}
}
func csvRows(path, file string, headersOnly bool) ([][]string, bool) {
	var data []byte
	var deferred bool
	if headersOnly {
		data, deferred = csvHeader(path)
	}
	if data == nil && !deferred {
		var e error
		data, e = os.ReadFile(path)
		check(e)
	}
	return decodeCSV(data, file, nil), deferred
}

// Both the raw Excel audit and the typed reader use physical CSV positions.
func walkCSV(in io.Reader, visit func(*csv.Reader, []string, int) bool) (*csv.ParseError, int) {
	r := csv.NewReader(in)
	r.FieldsPerRecord = -1
	for {
		row, err := r.Read()
		if err == io.EOF {
			return nil, 0
		}
		if bad, ok := err.(*csv.ParseError); ok {
			return bad, len(row) + 1
		}
		check(err)
		line, _ := r.FieldPos(0)
		if !visit(r, row, line) {
			return nil, 0
		}
	}
}

func decodeCSV(data []byte, file string, out *csvFormatter) [][]string {
	if !utf8.Valid(data) {
		panic(M{"category": "data", "code": "error.data.encoding", "file": file, "message": "Invalid UTF-8: " + file, "expected": "UTF-8"})
	}
	input := strings.TrimPrefix(string(data), "\ufeff")
	lines := strings.Split(input, "\n")
	var rows [][]string
	bad, column := walkCSV(strings.NewReader(input), func(r *csv.Reader, row []string, line int) bool {
		if out != nil {
			out.begin(line)
		}
		for i, raw := range row {
			l, col := r.FieldPos(i)
			quoted := col <= len(lines[l-1]) && lines[l-1][col-1] == '"'
			if out != nil {
				out.cell(i, raw, quoted, len(row) == 1)
			}
			if !quoted {
				row[i] = strings.TrimSpace(raw)
			}
		}
		for len(rows) < line-1 {
			rows = append(rows, nil)
		}
		rows = append(rows, row)
		return true
	})
	if bad != nil {
		panic(M{"category": "data", "code": "error.data.invalid_csv", "file": file, "row": bad.Line, "column": column, "byteColumn": bad.Column, "message": bad.Error(), "expected": "comma-separated CSV with escaped double quotes"})
	}
	return rows
}

func excelRows(ob *openBook, name string, headersOnly bool) ([][]string, bool) {
	opts := excelize.Options{RawCellValue: true}
	var rows [][]string
	deferred := false
	if headersOnly {
		iter, e := ob.file.Rows(name)
		check(e)
		defer iter.Close()
		for iter.Next() {
			row, e := iter.Columns(opts)
			check(e)
			if len(rows) == 0 && globalHeader(at(row, 0)) {
				headersOnly = false
				break
			}
			if !strings.HasPrefix(at(row, 0), "##") {
				deferred = true
				break
			}
			rows = append(rows, row)
		}
		check(iter.Error())
	}
	if !headersOnly {
		var e error
		rows, e = ob.file.GetRows(name, opts)
		check(e)
	}
	if len(rows) == 0 || !strings.HasPrefix(at(rows[0], 0), "##") {
		return nil, false
	}
	normalizeDates(ob, name, rows)
	return rows, deferred
}

func (s *sheet) loadRows(books map[string]*openBook) {
	if !s.deferred {
		return
	}
	var rows [][]string
	if s.name == "" {
		rows, _ = csvRows(s.abs, s.file, false)
	} else {
		ob := books[s.abs]
		if ob == nil {
			ob = openExcel(s.abs)
			books[s.abs] = ob
		}
		rows, _ = excelRows(ob, s.name, false)
	}
	if len(rows) < s.start || !slices.EqualFunc(s.rows[:s.start], rows[:s.start], slices.Equal[[]string]) ||
		len(rows) > s.start && strings.HasPrefix(at(rows[s.start], 0), "##") {
		schemaErr("Header changed during query: %s", s.input())
	}
	s.rows = rows
	s.deferred = false
}
