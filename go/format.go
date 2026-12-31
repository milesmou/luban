package main

import (
	"bytes"
	"os"
	"slices"
	"strings"
)

// encoding/csv.Writer would quote unquoted leading spaces, changing Luban's
// trim semantics. Preserve significant quoting and normalize record endings.
type csvFormatter struct {
	bytes.Buffer
	line int
}

func (w *csvFormatter) begin(line int) {
	for w.line < line {
		w.WriteString("\r\n")
		w.line++
	}
}
func (w *csvFormatter) cell(i int, v string, quoted, single bool) {
	if i > 0 {
		w.WriteByte(',')
	}
	if quoted && (strings.TrimSpace(v) != v || strings.ContainsAny(v, ",\"\r\n") || single && v == "") {
		w.WriteByte('"')
		w.WriteString(strings.ReplaceAll(strings.ReplaceAll(v, "\"", "\"\""), "\n", "\r\n"))
		w.WriteByte('"')
		w.line += strings.Count(v, "\n")
	} else {
		w.WriteString(v)
	}
}
func (s *sheet) prepareFormat() {
	data := existing(s.abs)
	out := csvFormatter{line: 1}
	out.WriteString("\ufeff")
	s.rows = decodeCSV(data, s.file, &out)
	lines := bytes.Count(data, []byte("\n"))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		lines++
	}
	out.begin(lines + 1)
	if bytes.Equal(data, out.Bytes()) {
		return
	}
	if !slices.EqualFunc(s.rows, decodeCSV(out.Bytes(), s.file, nil), slices.Equal[[]string]) {
		coded("data", "error.data.format_changed_values", "CSV values would change: "+s.file)
	}
	s.format = &plan{before: hash(data), path: s.abs, data: out.Bytes()}
}

func (p *project) formatCSV(stats M) {
	changes := []M{}
	var plans []*plan
	files := 0
	for _, t := range p.tables {
		s := t.s
		if s.name != "" {
			continue
		}
		files++
		if op := s.format; op != nil {
			plans = append(plans, op)
			changes = append(changes, M{"action": "update", "path": relativePath(op.path)})
		}
	}
	stats["csvFiles"], stats["updated"], stats["unchanged"] = files, len(plans), files-len(plans)
	stats["changes"] = changes
	if p.opt["dryRun"] != nil {
		stats["dryRun"] = true
		return
	}
	verify := func(op *plan) {
		if snapshot(existing(op.path)) != op.before {
			panic(M{"category": "output", "code": "error.output.input_changed", "file": op.path, "message": "CSV changed during format: " + op.path})
		}
	}
	staged := make([]string, len(plans))
	for i, op := range plans {
		verify(op)
		st, err := os.Stat(op.path)
		check(err)
		if st.Mode().Perm()&0222 == 0 {
			coded("output", "error.output.read_only", "Read-only CSV: "+op.path)
		}
		staged[i] = stage(op.path, op.data, st.Mode().Perm())
		defer os.Remove(staged[i])
	}
	for _, op := range plans {
		verify(op)
	}
	for i, op := range plans {
		verify(op)
		check(os.Rename(staged[i], op.path))
	}
}
