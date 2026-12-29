package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

var utcPlusEight = time.FixedZone("UTC+8", 8*3600)

func unixSeconds(s string) (int64, error) {
	// ParseExact in the original reader requires two digits for HH, mm and ss.
	_, clock, hasTime := strings.Cut(s, " ")
	layout := "2006-1-2"
	if hasTime {
		switch len(clock) {
		case 2:
			layout += " 15"
		case 5:
			layout += " 15:04"
		case 8:
			layout += " 15:04:05"
		default:
			return 0, fmt.Errorf("invalid datetime %q", s)
		}
		if clock[0] < '0' || clock[0] > '9' || clock[1] < '0' || clock[1] > '9' {
			return 0, fmt.Errorf("invalid hour %q", s)
		}
	}
	tm, e := time.ParseInLocation(layout, s, utcPlusEight)
	if e != nil {
		return 0, e
	}
	if tm.Year() == 0 {
		return 0, fmt.Errorf("invalid year %q", s)
	}
	return tm.Unix(), nil
}

type excelFormat int

const (
	numeric excelFormat = iota
	dateTime
	elapsed
)

type openBook struct {
	file     *excelize.File
	mac      bool
	styles   []excelFormat
	hasDates bool
}

func openExcel(path string) *openBook {
	book, e := excelize.OpenFile(path)
	check(e)
	props, e := book.GetWorkbookProps()
	check(e)
	ob := &openBook{
		file: book,
		mac:  props.Date1904 != nil && *props.Date1904,
	}
	for id := 0; ; id++ {
		style, e := book.GetStyle(id)
		if e != nil {
			break
		}
		kind := classifyFormat(style)
		ob.styles = append(ob.styles, kind)
		if kind != numeric {
			ob.hasDates = true
		}
	}
	return ob
}

func (ob *openBook) close() {
	if ob != nil && ob.file != nil {
		ob.file.Close()
	}
}

func classifyFormat(style *excelize.Style) excelFormat {
	if style.CustomNumFmt == nil {
		n := style.NumFmt
		switch {
		case n == 46:
			return elapsed
		case n >= 14 && n <= 22 || n >= 27 && n <= 36 || n == 45 || n == 47 || n >= 50 && n <= 58:
			return dateTime
		}
		return numeric
	}
	// Quoted text, escapes, colors and locale codes are not date components.
	format := strings.ToLower(*style.CustomNumFmt)
	result := numeric
	for len(format) > 0 {
		ch := format[0]
		format = format[1:]
		switch ch {
		case '"':
			_, format, _ = strings.Cut(format, "\"")
		case '\\', '_', '*':
			if len(format) > 0 {
				format = format[1:]
			}
		case '[':
			var token string
			token, format, _ = strings.Cut(format, "]")
			switch token {
			case "h", "hh", "m", "mm", "s", "ss":
				return elapsed
			}
		case 'y', 'm', 'd', 'h', 's':
			result = dateTime
		}
	}
	return result
}

func excelText(serial float64, mac bool, kind excelFormat) string {
	days, frac := math.Modf(serial)
	// The C# reader rounds to milliseconds before converting to Unix seconds.
	ms := int64(math.Round(frac * 86400000))
	if kind == elapsed {
		total := int64(days)*86400000 + ms
		prefix := ""
		if total < 0 {
			prefix = "-"
			total = -total
		}
		if total >= 86400000 {
			prefix += fmt.Sprintf("%d.", total/86400000)
		}
		text := fmt.Sprintf("%s%02d:%02d:%02d", prefix, total/3600000%24, total/60000%60, total/1000%60)
		if total%1000 != 0 {
			text += fmt.Sprintf(".%03d0000", total%1000)
		}
		return text
	}
	day, e := excelize.ExcelDateToTime(days, mac)
	check(e)
	return day.Add(time.Duration(ms) * time.Millisecond).Format(time.DateTime)
}

// Excel stores booleans as 0/1 (t="b") and dates as serial numbers when RawCellValue is enabled.
func normalizeDates(ob *openBook, name string, rows [][]string) {
	for i, row := range rows {
		for j, value := range row {
			if value == "0" || value == "1" {
				cell, e := excelize.CoordinatesToCellName(j+1, i+1)
				check(e)
				typ, e := ob.file.GetCellType(name, cell)
				check(e)
				if typ == excelize.CellTypeBool {
					if value == "1" {
						rows[i][j] = "true"
					} else {
						rows[i][j] = "false"
					}
					continue
				}
			}
			if !ob.hasDates {
				continue
			}
			serial, e := strconv.ParseFloat(value, 64)
			if e != nil {
				continue
			}
			cell, e := excelize.CoordinatesToCellName(j+1, i+1)
			check(e)
			id, e := ob.file.GetCellStyle(name, cell)
			check(e)
			kind := numeric
			if id >= 0 && id < len(ob.styles) {
				kind = ob.styles[id]
			} else if style, err := ob.file.GetStyle(id); err == nil {
				kind = classifyFormat(style)
			}
			if kind != numeric {
				typ, e := ob.file.GetCellType(name, cell)
				check(e)
				if typ == excelize.CellTypeSharedString || typ == excelize.CellTypeInlineString || typ == excelize.CellTypeBool {
					continue
				}
				rows[i][j] = excelText(serial, ob.mac, kind)
			}
		}
	}
}
