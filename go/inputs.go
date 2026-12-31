package main

import (
	"bufio"
	"bytes"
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
func csvRows(path, file string) ([][]string, bool) {
	data, deferred := csvHeader(path)
	if data == nil && !deferred {
		var e error
		data, e = os.ReadFile(path)
		check(e)
	}
	return decodeCSV(data, file, nil), deferred
}

// Both the raw Excel audit and the typed reader use physical CSV positions.
func walkCSV(in io.Reader, reuse bool, visit func(*csv.Reader, []string, int) bool) (*csv.ParseError, int) {
	r := csv.NewReader(in)
	r.FieldsPerRecord = -1
	r.ReuseRecord = reuse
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
	var rows [][]string
	readCSV(bytes.NewReader(data), file, out, func(r int, row []string) {
		for len(rows) < r {
			rows = append(rows, nil)
		}
		rows = append(rows, slices.Clone(row))
	})
	return rows
}

// Keep only the reader's lookahead and current record. FieldPos uses byte
// columns on physical lines, including quoted multiline cells.
func readCSV(input io.Reader, file string, out *csvFormatter, visit func(int, []string)) {
	in := bufio.NewReader(input)
	if head, _ := in.Peek(3); string(head) == "\ufeff" {
		_, err := in.Discard(3)
		check(err)
	}
	var raw bytes.Buffer
	var offset int64
	physical := 1
	bad, column := walkCSV(io.TeeReader(in, &raw), true, func(r *csv.Reader, row []string, line int) bool {
		n := r.InputOffset()
		record := raw.Next(int(n - offset))
		offset = n
		if !utf8.Valid(record) {
			panic(M{"category": "data", "code": "error.data.encoding", "file": file, "row": line, "message": "Invalid UTF-8", "expected": "UTF-8"})
		}
		if out != nil {
			out.begin(line)
		}
		for i, v := range row {
			trimmed := strings.TrimSpace(v)
			if out == nil && len(v) == len(trimmed) {
				continue
			}
			l, col := r.FieldPos(i)
			for physical < l {
				record = record[bytes.IndexByte(record, '\n')+1:]
				physical++
			}
			quoted := col <= len(record) && record[col-1] == '"'
			if out != nil {
				out.cell(i, v, quoted, len(row) == 1)
			}
			if !quoted {
				row[i] = trimmed
			}
		}
		physical += bytes.Count(record, []byte{'\n'})
		visit(line-1, row)
		return true
	})
	if bad != nil {
		panic(M{"category": "data", "code": "error.data.invalid_csv", "file": file, "row": bad.Line, "column": column, "byteColumn": bad.Column, "message": bad.Error(), "expected": "comma-separated CSV with escaped double quotes"})
	}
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

func (s *sheet) records(books map[string]*openBook, visit func(int, []string)) {
	if s.deferred && s.name == "" {
		file, err := os.Open(s.abs)
		check(err)
		defer file.Close()
		seen := 0
		readCSV(file, s.file, nil, func(r int, row []string) {
			if r < s.start {
				if !slices.Equal(s.rows[r], row) {
					schemaErr("CSV header changed: %s", s.file)
				}
				seen++
				return
			}
			if r == s.start && strings.HasPrefix(at(row, 0), "##") {
				schemaErr("CSV header changed: %s", s.file)
			}
			visit(r, row)
		})
		if seen != s.start {
			schemaErr("CSV header changed: %s", s.file)
		}
		return
	}
	s.loadWorkbook(books)
	for r := s.start; r < len(s.rows); r++ {
		visit(r, s.rows[r])
	}
}
func (s *sheet) loadWorkbook(books map[string]*openBook) {
	if !s.deferred {
		return
	}
	var rows [][]string
	ob := books[s.abs]
	if ob == nil {
		ob = openExcel(s.abs)
		books[s.abs] = ob
	}
	rows, _ = excelRows(ob, s.name, false)
	if len(rows) < s.start || !slices.EqualFunc(s.rows[:s.start], rows[:s.start], slices.Equal[[]string]) ||
		len(rows) > s.start && strings.HasPrefix(at(rows[s.start], 0), "##") {
		schemaErr("Header changed during query: %s", s.input())
	}
	s.rows = rows
	s.deferred = false
}
