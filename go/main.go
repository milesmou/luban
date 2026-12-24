package main

import (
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
var help string

type M = map[string]any
type options map[string][]string
type project struct {
	args                                       []string
	filters                                    map[string]string
	offset, limit                              int
	variantChoices                             map[string][]string
	issues                                     []M
	groupNames                                 map[string]string
	defaults, defined                          []string
	opt                                        options
	extra, variants                            map[string]string
	dir, target, module, manager, action, name string
	groups                                     []string
	hidden                                     map[string]string
	sheets                                     map[string]*sheet
	tables                                     []*table
	beans                                      map[string]*bean
	enums                                      map[string]*enum
	checks                                     []func()
	order                                      []string
}

func (o options) val(k, d string) string {
	if a := o[k]; len(a) > 0 {
		return a[len(a)-1]
	}
	return d
}
func (p *project) x(t, k, d string) string {
	for t != "" {
		if v, ok := p.extra[t+"."+k]; ok {
			return v
		}
		if i := strings.LastIndexByte(t, '.'); i >= 0 {
			t = t[:i]
		} else {
			t = ""
		}
	}
	if v, ok := p.extra[k]; ok {
		return v
	}
	return d
}
func (p *project) boolean(family, key string, def bool) bool {
	switch strings.ToLower(p.x(family, key, "")) {
	case "":
		return def
	case "false", "0":
		return false
	case "true", "1":
		return true
	}
	coded("validation", "error.env.invalid_bool_option", "Invalid bool option "+key)
	return false
}
func split(s string) []string {
	return strings.FieldsFunc(s, func(c rune) bool { return c == ',' || c == '|' })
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
func cli(msg string, a ...any) {
	panic(M{"category": "cli", "code": "error.cli.argument", "message": fmt.Sprintf(msg, a...)})
}
func schemaErr(msg string, a ...any) { fail("schema", msg, a...) }
func encode(v any) []byte            { b, e := json.Marshal(v); check(e); return b }

var identifier = regexp.MustCompile("^[a-zA-Z_][a-zA-Z_0-9]*$")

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
	p := &project{limit: -1, variantChoices: map[string][]string{}, opt: o, extra: map[string]string{}, variants: map[string]string{}, beans: map[string]*bean{}, enums: map[string]*enum{}, sheets: map[string]*sheet{}}
	alias := map[string]string{"-c": "codeTarget", "-d": "dataTarget", "-x": "xargs", "-t": "target", "-o": "outputTable", "-g": "group", "-i": "includeTag", "-e": "excludeTag", "-v": "verbose", "-h": "help"}
	var pos []string
	for i := 0; i < len(args); i++ {
		k, v, eq := strings.Cut(args[i], "=")
		if !strings.HasPrefix(k, "-") || len(pos) >= 2 && (pos[0] == "get" || pos[0] == "refs") && regexp.MustCompile("^-[0-9]+$").MatchString(k) {
			if len(pos) != i {
				cli("Unknown option: %s", args[i])
			}
			pos = append(pos, args[i])
			continue
		}
		if a, ok := alias[k]; ok {
			k = a
		} else {
			k = strings.TrimPrefix(k, "--")
		}
		multi := false
		switch k {
		case "help", "version", "verbose", "dryRun":
			if eq {
				cli("Unexpected value for --%s", k)
			}
			o[k] = []string{"true"}
			continue
		case "codeTarget", "dataTarget", "xargs", "outputTable", "group", "includeTag", "excludeTag", "defineGroup", "variant":
			multi = true
		case "dataDir", "target", "manager", "fieldNaming", "topModule", "dataVersion", "limit", "offset", "where":
		default:
			cli("Unknown option: %s", args[i])
		}
		if !eq {
			if i+1 == len(args) || strings.HasPrefix(args[i+1], "-") {
				cli("Missing value for --%s", k)
			}
			i++
			v = args[i]
		}
		o[k] = append(o[k], v)
		for multi && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			i++
			o[k] = append(o[k], args[i])
		}
	}
	for k, m := range map[string]map[string]string{"xargs": p.extra, "variant": p.variants} {
		for _, arg := range o[k] {
			a, b, ok := strings.Cut(arg, "=")
			if !ok || a == "" {
				coded("cli", "error.cli.invalid_xargs", "Expected key=value: "+arg)
			}
			m[a] = b
		}
	}
	if len(pos) > 0 {
		p.action = pos[0]
		switch p.action {
		case "list", "schema":
			if len(pos) != 1 {
				cli("Unexpected argument")
			}
		case "info", "get", "refs":
			if len(pos) < 2 || p.action == "refs" && len(pos) != 3 {
				cli("Expected table name and record key for refs, or table name for info/get")
			}
			p.name = pos[1]
			p.args = pos[2:]
		default:
			cli("Unknown command: %s", pos[0])
		}
	}
	styles := []string{"original", "language", "camelCase", "PascalCase", "snake_case"}
	for _, style := range o["fieldNaming"] {
		if !slices.Contains(styles, style) {
			panic(M{"category": "cli", "code": "error.cli.invalid_field_naming", "message": "Invalid --fieldNaming: " + style, "value": style, "expected": styles})
		}
	}
	p.parseFilters()
	p.checkExtras()
	if p.action != "" && (o["codeTarget"] != nil || o["dataTarget"] != nil || o["dryRun"] != nil) {
		cli("Inspection cannot be combined with generation.")
	}
	if o["dataVersion"] != nil && !regexp.MustCompile("^[A-Za-z0-9_.-]{1,128}$").MatchString(o.val("dataVersion", "")) {
		cli("Invalid --dataVersion")
	}
	p.dir = o.val("dataDir", ".")
	if o["dataDir"] == nil {
		if st, e := os.Stat("Data"); e == nil && st.IsDir() {
			p.dir = "Data"
		}
	}
	p.target = o.val("target", "all")
	p.manager = o.val("manager", "Tables")
	p.module = o.val("topModule", "cfg")
	if !valid(p.manager) || p.module != "" && !qualified(p.module) || !regexp.MustCompile("^[a-zA-Z0-9_-][a-zA-Z0-9_.-]*$").MatchString(p.target) || strings.HasSuffix(p.target, ".") {
		cli("Invalid manager, module or target")
	}
	groups := o["defineGroup"]
	if groups == nil {
		groups = []string{"c", "s", "e:optional"}
	}
	p.groupNames = map[string]string{}
	for _, g := range groups {
		for _, v := range strings.Split(g, ",") {
			names, flag, _ := strings.Cut(v, ":")
			aliases := split(names)
			for _, n := range aliases {
				p.groupNames[n] = aliases[0]
				if !strings.EqualFold(flag, "optional") && !strings.EqualFold(flag, "false") {
					p.defaults = append(p.defaults, n)
				}
				p.defined = append(p.defined, n)
				p.groups = append(p.groups, n)
			}
		}
	}
	if g := o["group"]; g != nil {
		p.groups = split(strings.Join(g, ","))
	} else if g := map[string]string{"client": "c", "server": "s", "editor": "e"}[p.target]; g != "" {
		p.groups = []string{g}
	}
	p.checkGroups(p.groups)
	var codes []string
	exportBin := false
	for _, k := range o["codeTarget"] {
		if !slices.Contains(codeTargets, k) {
			unknownTarget(k, true)
		}
		codes = unique(codes, k)
		if p.x(k, "outputCodeDir", "") == "" || p.x("bin", "outputDataDir", "") != "" {
			exportBin = true
		}
	}
	for _, k := range o["dataTarget"] {
		if k != "bin" {
			unknownTarget(k, false)
		}
		exportBin = true
	}
	o["codeTarget"] = codes
	if exportBin {
		o["dataTarget"] = []string{"bin"}
	}
	return p
}
func (p *project) checkGroups(groups []string) {
	for _, g := range groups {
		if !slices.Contains(p.defined, g) {
			panic(M{"category": "schema", "code": "error.def.target.group_not_defined", "message": "Unknown group " + g})
		}
	}
}
func (p *project) active(groups []string) bool {
	if len(groups) == 0 {
		groups = p.defaults
	}
	for _, g := range groups {
		if slices.ContainsFunc(p.groups, func(k string) bool { return p.groupNames[k] == p.groupNames[g] }) {
			return true
		}
	}
	return false
}
func (p *project) run() any {
	o := p.opt
	if o["verbose"] != nil {
		fmt.Fprintln(os.Stderr, "Loading", filepath.Clean(p.dir))
	}
	p.scan()
	p.schema()
	p.checkVariants()
	if p.action != "" {
		return p.inspect()
	}
	generating := len(o["codeTarget"])+len(o["dataTarget"]) > 0
	if generating && len(p.visible()) == 0 {
		dir, err := filepath.Abs(p.dir)
		check(err)
		panic(M{"category": "schema", "code": "error.schema.no_tables", "dataDir": dir, "target": p.target, "groups": p.groups, "message": "No visible tables in " + dir, "hint": "Check --dataDir, # filenames, sheet headers and target groups."})
	}
	records := p.validate(nil)
	stats := M{"version": 1, "ok": true, "exitCode": 0, "errors": []any{}, "tables": len(p.tables), "records": records}
	if generating {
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
				if e["category"] == "output" {
					e["category"] = "runtime"
					e["code"] = "error.io"
				}
				e = M{"version": 1, "exitCode": 1, "ok": false, "errors": []M{e}}
			}
			e["errorCount"] = len(e["errors"].([]M))
			fmt.Fprintln(os.Stderr, string(encode(e)))
			os.Exit(1)
		}
	}()
	p := parse(os.Args[1:])
	if p.opt["help"] != nil {
		fmt.Fprint(os.Stderr, help)
		return
	}
	if p.opt["version"] != nil {
		fmt.Fprintln(os.Stderr, "Luban 1.0.6 (Go)")
		return
	}
	fmt.Println(string(encode(p.run())))
}
