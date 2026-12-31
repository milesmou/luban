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
func unknownTarget(name string, code bool) {
	kind, choices := "data", []string{"bin"}
	if code {
		kind = "code"
		choices = codeTargets
	}
	panic(M{"category": "other", "code": "error.behaviour.not_exists", "message": "Unknown " + kind + " target: " + name, "target": name, "expected": choices})
}

func (p *project) checkExtras() {
	if len(p.extra) == 0 {
		return
	}
	keys := []string{"outputCodeDir", "outputDataDir", "outputFile", "cleanUpOutputDir", "bin.fileExt", "cs.vector"}
	for _, target := range slices.Concat(codeTargets, []string{"bin"}) {
		keys = append(keys, target+".cleanUpOutputDir")
		if target == "bin" {
			keys = append(keys, "bin.outputDataDir")
		} else {
			keys = append(keys, target+".outputCodeDir", target+".outputFile")
		}
	}
	for _, k := range slices.Sorted(maps.Keys(p.extra)) {
		if !slices.Contains(keys, k) {
			unknown("option", k)
		}
	}
	if v, ok := p.extra["cs.vector"]; ok && v != "dotnet" && v != "unity" {
		panic(M{"category": "cli", "code": "error.cli.invalid_option", "option": "cs.vector", "value": v, "expected": []string{"dotnet", "unity"}, "message": "Invalid cs.vector: " + v})
	}
}
func (p *project) parseFilters() {
	if p.opt["count"] != nil || p.opt["fields"] != nil {
		if p.opt["count"] != nil && (p.opt["fields"] != nil || p.opt["limit"] != nil || p.opt["offset"] != nil) {
			cli("--count cannot be combined with --fields, --limit or --offset")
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
					cli("Expected --where field=value")
				}
				if _, dup := p.filters[field]; dup {
					cli("Duplicate filter %s", field)
				}
				p.filters[field] = value
			}
			continue
		}
		n, e := strconv.Atoi(a[0])
		if e != nil || n < 0 || len(a) != 1 {
			cli("--%s requires one non-negative integer", k)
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
	case "":
		if p.opt["checkExcel"] != nil {
			mode = auditMode
		}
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
		{"target", "t", "<name>", "all, client (c), server (s)", false, generateMode | queryMode | getMode},
		{"checkExcel", "", "", "read-only CSV compatibility audit (standalone, with --dataDir)", false, auditMode},
		{"where", "", "field=value", "get: exact scalar match; repeat for AND", false, getMode},
		{"limit", "", "N", "get: page size after filtering", false, getMode},
		{"offset", "", "N", "get: zero-based offset", false, getMode},
		{"fields", "", "id,title", "get: visible fields in requested order", false, getMode},
		{"count", "", "", "get: matching count, without paging or --fields", false, getMode},
		{"codeTarget", "c", "<names>", "cs, ts, js, gd; includes Bin unless --codeOnly", true, generateMode},
		{"dataTarget", "d", "<name>", "bin (.bin)", true, generateMode},
		{"codeOnly", "", "", "generate only code (requires -c, excludes -d)", false, generateMode},
		{"out", "", "<dir>", "root containing target subdirectories, e.g. ts/ and bin/", false, generateMode},
		{"codeDir", "", "<dir>", "exact code directory for a single language", false, generateMode},
		{"binDir", "", "<dir>", "exact Bin directory", false, generateMode},
		{"file", "", "<name>", "output filename for one language", false, generateMode},
		{"ext", "", "<suffix>", "Bin extension (default bin, excludes csv and xlsx)", false, generateMode},
		{"unity", "", "", "use UnityEngine vectors (requires -c cs)", false, generateMode},
		{"noClean", "", "", "keep obsolete generated files", false, generateMode},
		{"dryRun", "", "", "preview format or generation without writing", false, generateMode | formatMode},
		{"xargs", "x", "<k=v>", "outputCodeDir, outputDataDir, outputFile, cleanUpOutputDir, bin.fileExt, cs.vector", true, generateMode},
		{"topModule", "", "<ns>", "top module (default cfg, empty for none)", false, generateMode | queryMode | getMode},
		{"fieldNaming", "", "<style>", "original (default), language, camelCase, PascalCase or snake_case", false, generateMode | queryMode | getMode},
		{"manager", "", "<name>", "root manager class (default Tables)", false, generateMode | queryMode | getMode},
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
	if p.action != "" || o["checkExcel"] != nil {
		return
	}
	var codes []string
	for _, k := range o["codeTarget"] {
		if !slices.Contains(codeTargets, k) {
			unknownTarget(k, true)
		}
		codes = unique(codes, k)
	}
	for _, k := range o["dataTarget"] {
		if k != "bin" {
			unknownTarget(k, false)
		}
	}
	if o["codeOnly"] != nil && (len(codes) == 0 || o["dataTarget"] != nil) {
		cli("--codeOnly requires -c and excludes -d")
	}
	exportBin := o["dataTarget"] != nil || len(codes) > 0 && o["codeOnly"] == nil
	if !exportBin && len(codes) == 0 && o["dryRun"] != nil {
		panic(M{"category": "cli", "code": "error.cli.dry_run_without_target", "option": "--dryRun", "message": "--dryRun requires -c or -d"})
	}
	for _, k := range []string{"out", "codeDir", "binDir", "file", "ext", "unity", "noClean"} {
		if o[k] == nil {
			continue
		}
		v := o.val(k, "")
		valid := len(o[k]) == 1 && strings.TrimSpace(v) != "" && (len(codes) > 0 || exportBin)
		var key, target string
		switch k {
		case "codeDir", "file":
			valid = valid && len(codes) == 1
			if valid {
				target = codes[0]
			}
			key = "outputCodeDir"
			if k == "file" {
				key = "outputFile"
			}
		case "binDir":
			valid = valid && exportBin
			key, target = "outputDataDir", "bin"
		case "ext":
			valid = valid && exportBin
			key = "bin.fileExt"
		case "unity":
			valid = valid && slices.Contains(codes, "cs")
			key, v = "cs.vector", "unity"
		case "noClean":
			key, v = "cleanUpOutputDir", "false"
			for extra := range p.extra {
				if strings.HasSuffix(extra, "."+key) {
					valid = false
				}
			}
		}
		_, global := p.extra[key]
		_, local := p.extra[target+"."+key]
		if !valid || global || local {
			panic(M{"category": "cli", "code": "error.cli.invalid_output_option", "option": "--" + k, "value": o.val(k, ""), "message": "Invalid or conflicting output option --" + k})
		}
		if key != "" {
			p.extra[key] = v
		}
	}
	if ext := p.extra["bin.fileExt"]; sourceName("bin." + strings.TrimSpace(ext)) {
		panic(M{"category": "cli", "code": "error.cli.invalid_extension", "option": "bin.fileExt", "value": ext, "message": "Reserved input extension: " + ext})
	}
	if o["codeOnly"] != nil && p.x("bin", "outputDataDir", "") != "" {
		cli("--codeOnly conflicts with outputDataDir")
	}
	o["codeTarget"] = codes
	if exportBin {
		o["dataTarget"] = []string{"bin"}
	}
}
