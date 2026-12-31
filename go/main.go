package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

//go:embed help.txt
var helpTemplate string
var help, optionByFlag = optionHelp(helpTemplate)

var version = "2.0.0"

var (
	identifier = regexp.MustCompile("^[a-zA-Z_][a-zA-Z_0-9]*$")
	negNumber  = regexp.MustCompile("^-(?:[0-9]+(?:[.][0-9]*)?|[.][0-9]+)(?:[eE][+-]?[0-9]+)?$")

	allGroups = []string{"c", "s"}
)

type M = map[string]any
type options map[string][]string
type project struct {
	args                                       []string
	filters                                    map[string]string
	offset, limit                              int
	issues                                     []M
	opt                                        options
	dir, target, module, manager, action, name string
	groups                                     []string
	sheets                                     map[string]*sheet
	tables, visibleTables                      []*table
	csvCount                                   int
	checks                                     []refCheck
	visit                                      func(*table, []any, int, []refCheck)
	issueIndex                                 map[string]M
	byName                                     map[string]*table
}

func (o options) val(k, d string) string {
	if a := o[k]; len(a) > 0 {
		return a[len(a)-1]
	}
	return d
}
func split(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "|")
}
func check(e error) {
	if e != nil {
		panic(e)
	}
}
func fail(cat, msg string, args ...any) {
	panic(M{"category": cat, "code": "error." + cat, "message": fmt.Sprintf(msg, args...)})
}
func coded(category, code, msg string) { panic(M{"category": category, "code": code, "message": msg}) }
func schemaErr(msg string, a ...any)   { fail("schema", msg, a...) }
func encode(v any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	check(enc.Encode(v))
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
}

func valid(s string) bool { return identifier.MatchString(s) }
func qualified(s string) bool {
	for _, v := range strings.Split(s, ".") {
		if !valid(v) {
			return false
		}
	}
	return true
}
func unique(a []string, s string) []string {
	if !slices.Contains(a, s) {
		return append(a, s)
	}
	return a
}
func parse(args []string) *project {
	o := options{}
	p := &project{limit: -1, opt: o, sheets: map[string]*sheet{}}
	var pos []string
	for i := 0; i < len(args); i++ {
		k, v, eq := strings.Cut(args[i], "=")
		if !strings.HasPrefix(k, "-") || len(pos) >= 2 && (pos[0] == "get" || pos[0] == "refs") && negNumber.MatchString(k) {
			if len(pos) != i {
				unknown("option", args[i])
			}
			pos = append(pos, args[i])
			continue
		}
		spec, ok := optionByFlag[k]
		if !ok {
			unknown("option", args[i])
		}
		k = spec.name
		if o[k] != nil && k != "where" && k != "fields" && !spec.multi {
			if !eq && spec.value != "" && i+1 < len(args) {
				v = args[i+1]
			}
			optionError("duplicate_option", k, append(slices.Clone(o[k]), v))
		}
		if spec.value == "" {
			if eq {
				optionError("unexpected_value", k, v)
			}
			o[k] = []string{"true"}
			continue
		}
		if !eq {
			if i+1 == len(args) || strings.HasPrefix(args[i+1], "-") {
				optionError("missing_value", k, "")
			}
			i++
			v = args[i]
		}
		o[k] = append(o[k], v)
		for spec.multi && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			i++
			o[k] = append(o[k], args[i])
		}
	}
	if len(pos) > 0 {
		p.action = pos[0]
		switch p.action {
		case "list", "schema", "format", "excel":
			if len(pos) != 1 {
				unknown("argument", pos[1])
			}
		case "info", "get", "refs", "deps":
			if len(pos) < 2 || p.action == "refs" && len(pos) < 3 {
				optionError("missing_argument", p.action, pos)
			}
			p.name = pos[1]
			p.args = pos[2:]
		default:
			unknown("command", pos[0])
		}
	}
	styles := []string{"original", "language", "camelCase", "PascalCase", "snake_case"}
	for _, style := range o["naming"] {
		if !slices.Contains(styles, style) {
			panic(M{"category": "cli", "code": "error.cli.invalid_field_naming", "message": "Invalid --naming: " + style, "value": style, "expected": styles})
		}
	}
	p.checkMode()
	p.parseFilters()

	p.dir = o.val("dataDir", ".")
	if o["dataDir"] == nil {
		if st, e := os.Stat("Data"); e == nil && st.IsDir() {
			p.dir = "Data"
		}
	}
	p.target = o.val("target", "all")
	if p.target != "all" && !slices.Contains(allGroups, p.target) {
		panic(M{"category": "cli", "code": "error.cli.invalid_target", "option": "--target", "value": p.target, "expected": []string{"all", "c", "s"}, "message": "Invalid target: " + p.target})
	}
	p.manager = o.val("manager", "Tables")
	p.module = o.val("module", "cfg")
	if !valid(p.manager) {
		optionError("invalid_identifier", "manager", p.manager)
	}
	if p.module != "" && !qualified(p.module) {
		optionError("invalid_identifier", "module", p.module)
	}
	p.groups = slices.Clone(allGroups)
	if p.target != "all" {
		p.groups = []string{p.target}
	}
	p.configureOutputs()
	return p
}
func (p *project) checkGroups(groups []string) {
	for _, g := range groups {
		if !slices.Contains(allGroups, g) {
			panic(M{"category": "schema", "code": "error.def.target.group_not_defined", "message": "Unknown group " + g})
		}
	}
}
func (p *project) active(groups []string) bool {
	if len(groups) == 0 {
		return true
	}
	for _, g := range groups {
		if slices.Contains(p.groups, g) {
			return true
		}
	}
	return false
}
func (p *project) run() any {
	o := p.opt
	p.scan()
	if p.action == "excel" {
		return p.excelReport()
	}
	p.schema()
	if p.action != "" && p.action != "format" {
		return p.inspect()
	}
	generating := len(o["codeTarget"])+len(o["bin"]) > 0
	if generating && len(p.visibleTables) == 0 {
		dir, err := filepath.Abs(p.dir)
		check(err)
		panic(M{"category": "schema", "code": "error.schema.no_tables", "dataDir": dir, "target": p.target, "groups": p.groups, "message": "No visible tables in " + dir, "hint": "Check --dataDir, CSV/XLSX files, sheet headers and target groups."})
	}
	records := p.validate(nil)
	stats := M{"version": 1, "ok": true, "exitCode": 0, "errors": []any{}, "tables": len(p.tables), "records": records}
	if p.action == "format" {
		p.formatCSV(stats)
	} else if generating {
		p.generate(stats)
	}
	return stats
}
func main() {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(M)
			if !ok {
				e = M{"category": "runtime", "code": "error.runtime", "message": fmt.Sprint(r)}
			}
			if e["errors"] == nil {
				if e["code"] == "error.output" {
					e["category"] = "runtime"
					e["code"] = "error.io"
				}
				e = M{"version": 1, "exitCode": 1, "ok": false, "errors": []M{e}}
			}
			issues := e["errors"].([]M)
			for _, issue := range issues {
				if issue["severity"] == nil {
					issue["severity"] = "error"
				}
			}
			e["errorCount"] = len(issues)
			fmt.Fprintln(os.Stderr, string(encode(e)))
			os.Exit(1)
		}
	}()
	p := parse(os.Args[1:])
	if p.opt["help"] != nil {
		fmt.Fprint(os.Stderr, strings.Replace(help, "{{VERSION}}", version, 1))
		return
	}
	if p.opt["version"] != nil {
		fmt.Fprintf(os.Stderr, "Luban %s (Go)\n", version)
		return
	}
	fmt.Println(string(encode(p.run())))
}
