package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

var codeTargets = []string{"cs", "gd", "js", "ts"}

func unknown(kind, name string) {
	panic(M{"category": "cli", "code": "error.cli.unknown_" + kind, "message": "Unknown " + kind + ": " + name, kind: name})
}
func optionError(code, k string, v any) {
	panic(M{"category": "cli", "code": "error.cli." + code, "option": "--" + k, "value": v, "message": fmt.Sprintf("%s: --%s %v", code, k, v)})
}
func (p *project) parseFilters() {
	if p.opt["count"] != nil || p.opt["fields"] != nil {
		if p.opt["count"] != nil && (p.opt["fields"] != nil || p.opt["limit"] != nil || p.opt["offset"] != nil) {
			optionError("incompatible_option", "count", p.opt)
		}
	}
	for _, k := range []string{"limit", "offset", "where"} {
		a := p.opt[k]
		if len(a) == 0 {
			continue
		}
		if k == "where" {
			p.filters = map[string]string{}
			for _, expr := range a {
				field, value, ok := strings.Cut(expr, "=")
				if !ok || !valid(field) {
					optionError("invalid_filter", "where", expr)
				}
				if _, dup := p.filters[field]; dup {
					optionError("duplicate_filter", "where", expr)
				}
				p.filters[field] = value
			}
			continue
		}
		n, e := strconv.Atoi(a[0])
		if e != nil || n < 0 || len(a) != 1 {
			optionError("invalid_integer", k, a)
		}
		if k == "limit" {
			p.limit = n
		} else {
			p.offset = n
		}
	}
}

type optionMode uint8

const (
	generateMode optionMode = 1 << iota
	queryMode
	getMode
	auditMode
	formatMode
	allModes = generateMode | queryMode | getMode | auditMode | formatMode
)

func (p *project) checkMode() {
	mode := generateMode
	switch p.action {
	case "get":
		mode = getMode
	case "format":
		mode = formatMode
	case "excel":
		mode = auditMode
	case "":
	default:
		mode = queryMode
	}
	for _, k := range slices.Sorted(maps.Keys(p.opt)) {
		flag := "--" + k
		if optionByFlag[flag].modes&mode == 0 {
			panic(M{"category": "cli", "code": "error.cli.incompatible_option", "option": flag, "command": p.action, "value": p.opt[k], "message": "Incompatible option " + flag})
		}
	}
}

// Flags, aliases, value shapes and help are maintained together.
type optionSpec struct {
	name, alias, value, description string
	multi                           bool
	modes                           optionMode
}

func optionHelp(body string) (string, map[string]optionSpec) {
	byFlag := map[string]optionSpec{}
	var lines strings.Builder
	for _, opt := range []optionSpec{
		{"dataDir", "", "<dir>", "input directory (default: Data if present, else .)", false, allModes},
		{"target", "t", "<name>", "all, c or s", false, generateMode | queryMode | getMode},
		{"where", "", "field=value", "get: exact scalar match; repeat for AND", false, getMode},
		{"limit", "", "N", "get: page size after filtering", false, getMode},
		{"offset", "", "N", "get: zero-based offset", false, getMode},
		{"fields", "", "id,title", "get: visible fields in requested order", false, getMode},
		{"count", "", "", "get: matching count, without paging or --fields", false, getMode},
		{"codeTarget", "c", "<names>", "cs, ts, js, gd; includes Bin unless --codeOnly", true, generateMode},
		{"bin", "", "", "generate Bin only", false, generateMode},
		{"codeOnly", "", "", "generate only code (requires -c, excludes --bin)", false, generateMode},
		{"out", "", "<dir>", "root containing target subdirectories, e.g. ts/ and bin/", false, generateMode},
		{"codeDir", "", "<dir>", "exact code directory for a single language", false, generateMode},
		{"binDir", "", "<dir>", "exact Bin directory", false, generateMode},
		{"file", "", "<name>", "output filename for one language", false, generateMode},
		{"ext", "", "<suffix>", "Bin extension (default bin, excludes csv and xlsx)", false, generateMode},
		{"unity", "", "", "use UnityEngine vectors (requires -c cs)", false, generateMode},
		{"noClean", "", "", "keep obsolete generated files", false, generateMode},
		{"dryRun", "", "", "preview format or generation without writing", false, generateMode | formatMode},
		{"module", "", "<ns>", "top module (default cfg, empty for none)", false, generateMode},
		{"naming", "", "<style>", "original (default), language, camelCase, PascalCase or snake_case", false, generateMode},
		{"manager", "", "<name>", "root manager class (default Tables)", false, generateMode},
		{"help", "h", "", "show help", false, allModes},
		{"version", "", "", "print version", false, allModes},
	} {
		label := "--" + opt.name
		byFlag[label] = opt
		if opt.alias != "" {
			byFlag["-"+opt.alias] = opt
			label = "-" + opt.alias + ", " + label
		}
		if opt.value != "" {
			label += " " + opt.value
		}
		fmt.Fprintf(&lines, "  %-28s%s\n", label, opt.description)
	}
	return strings.Replace(body, "{{OPTIONS}}", strings.TrimSuffix(lines.String(), "\n"), 1), byFlag
}

func (p *project) configureOutputs() {
	o := p.opt
	if p.action != "" {
		return
	}
	codes := o["codeTarget"]
	for i, lang := range codes {
		if !slices.Contains(codeTargets, lang) {
			unknown("code_target", lang)
		}
		if slices.Contains(codes[:i], lang) {
			optionError("duplicate_target", "codeTarget", lang)
		}
	}
	hasCode := len(codes) > 0
	if hasCode && o["bin"] != nil {
		optionError("incompatible_option", "bin", codes)
	}
	hasBin := o["bin"] != nil || hasCode && o["codeOnly"] == nil
	if hasBin {
		o["bin"] = []string{"bin"}
	}
	if !hasCode && !hasBin && o["dryRun"] != nil {
		optionError("dry_run_without_target", "dryRun", true)
	}
	for _, k := range []string{"out", "codeOnly", "codeDir", "file", "binDir", "ext", "unity", "noClean", "module", "manager", "naming"} {
		if o[k] == nil {
			continue
		}
		v := o.val(k, "")
		ok := hasCode || hasBin
		switch k {
		case "codeDir", "file":
			ok = len(codes) == 1
		case "module", "manager", "naming", "codeOnly":
			ok = hasCode
		case "binDir", "ext":
			ok = hasBin
		case "unity":
			ok = slices.Contains(codes, "cs")
		}
		if !ok || k != "module" && strings.TrimSpace(v) == "" {
			optionError("invalid_output_option", k, v)
		}
	}
	if file := o.val("file", ""); strings.ContainsAny(file, "/\\") {
		optionError("invalid_output_option", "file", file)
	}
	if ext := o.val("ext", "bin"); !valid(ext) || sourceName("x."+ext) {
		optionError("invalid_extension", "ext", ext)
	}
}
