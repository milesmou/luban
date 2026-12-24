package main

import (
	"bufio"
	"encoding/csv"
	"github.com/xuri/excelize/v2"
	"io"
	"os"
	"slices"
	"strings"
	"unicode/utf8"
)

func verticalHeader(s string) bool {
	return strings.HasPrefix(s, "##column") || s == "##var#column" || strings.HasPrefix(s, "##var#column#")
}

// For horizontal tables, inspect only the header records on the first pass.
// Vertical layouts and global definitions carry schema in their data rows.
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
			if len(header) == 0 && verticalHeader(strings.TrimSuffix(strings.SplitN(start, ",", 2)[0], "\"")) {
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
	if !utf8.Valid(data) {
		fail("data", "%s is not valid UTF-8", file)
	}
	input := strings.TrimPrefix(string(data), "\ufeff")
	lines := strings.Split(input, "\n")
	r := csv.NewReader(strings.NewReader(input))
	r.FieldsPerRecord = -1
	var rows [][]string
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
		for len(rows) < line-1 {
			rows = append(rows, nil)
		}
		rows = append(rows, row)
	}
	return rows, deferred
}

func excelRows(book *excelize.File, name string, mac, headersOnly bool) ([][]string, bool) {
	opts := excelize.Options{RawCellValue: true}
	var rows [][]string
	deferred := false
	if headersOnly {
		iter, e := book.Rows(name)
		check(e)
		defer iter.Close()
		for iter.Next() {
			row, e := iter.Columns(opts)
			check(e)
			if len(rows) == 0 && verticalHeader(at(row, 0)) {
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
		rows, e = book.GetRows(name, opts)
		check(e)
	}
	if len(rows) == 0 || !strings.HasPrefix(at(rows[0], 0), "##") {
		return nil, false
	}
	normalizeDates(book, name, rows, mac)
	merged, e := book.GetMergeCells(name)
	check(e)
	for _, v := range merged {
		x, y, _ := excelize.CellNameToCoordinates(v.GetStartAxis())
		end, _, _ := excelize.CellNameToCoordinates(v.GetEndAxis())
		if x < end && y <= len(rows) && strings.HasPrefix(at(rows[y-1], 0), "##var") {
			a := rows[y-1]
			for len(a) < end {
				a = append(a, "")
			}
			a[end-1] = a[x-1] + "]"
			a[x-1] = "[" + a[x-1]
			rows[y-1] = a
		}
	}
	return rows, deferred
}

func (s *sheet) loadRows() {
	if !s.deferred {
		return
	}
	var rows [][]string
	if s.name == "" {
		rows, _ = csvRows(s.abs, s.file, false)
	} else {
		book, e := excelize.OpenFile(s.abs)
		check(e)
		defer book.Close()
		props, e := book.GetWorkbookProps()
		check(e)
		rows, _ = excelRows(book, s.name, props.Date1904 != nil && *props.Date1904, false)
	}
	if len(rows) < s.start || !slices.EqualFunc(s.rows[:s.start], rows[:s.start], slices.Equal[[]string]) ||
		len(rows) > s.start && strings.HasPrefix(at(rows[s.start], 0), "##") {
		schemaErr("Header changed during query: %s", s.input())
	}
	s.rows = rows
	s.deferred = false
}
