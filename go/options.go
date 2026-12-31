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
		if p.action != "get" {
			cli("--count and --fields require get")
		}
		if p.opt["count"] != nil && (p.opt["fields"] != nil || p.opt["limit"] != nil || p.opt["offset"] != nil) {
			cli("--count cannot be combined with --fields, --limit or --offset")
		}
	}
	for _, k := range []string{"limit", "offset", "where"} {
		a := p.opt[k]
		if len(a) == 0 {
			continue
		}
		if p.action != "get" {
			cli("--%s requires get", k)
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

// Flags, aliases, value shapes and help are maintained together.
type optionSpec struct {
	name, alias, value, description string
	multi                           bool
}

func optionHelp(body string) (string, map[string]optionSpec) {
	byFlag := map[string]optionSpec{}
	var lines strings.Builder
	for _, opt := range []optionSpec{
		{"dataDir", "", "<dir>", "input directory (default: Data if present, else .)", false},
		{"target", "t", "<name>", "all, client (c), server (s), or custom (all groups)", false},
		{"checkExcel", "", "", "read-only CSV compatibility audit (standalone, with --dataDir)", false},
		{"where", "", "field=value", "get: exact scalar match; repeat for AND", false},
		{"limit", "", "N", "get: page size after filtering", false},
		{"offset", "", "N", "get: zero-based offset", false},
		{"fields", "", "id,title", "get: visible fields in requested order", false},
		{"count", "", "", "get: matching count, without paging or --fields", false},
		{"codeTarget", "c", "<names>", "cs, ts, js, gd; includes Bin unless --codeOnly", true},
		{"dataTarget", "d", "<name>", "bin (.bin)", true},
		{"codeOnly", "", "", "generate only code (requires -c, excludes -d)", false},
		{"out", "", "<dir>", "root containing target subdirectories, e.g. ts/ and bin/", false},
		{"codeDir", "", "<dir>", "exact code directory for a single language", false},
		{"binDir", "", "<dir>", "exact Bin directory", false},
		{"dryRun", "", "", "preview changes with -c or -d without writing", false},
		{"xargs", "x", "<k=v>", "outputCodeDir, outputDataDir, outputFile, cleanUpOutputDir, bin.fileExt, cs.vector", true},
		{"topModule", "", "<ns>", "top module (default cfg, empty for none)", false},
		{"fieldNaming", "", "<style>", "original (default), language, camelCase, PascalCase or snake_case", false},
		{"manager", "", "<name>", "root manager class (default Tables)", false},
		{"help", "h", "", "show help", false},
		{"version", "", "", "print version", false},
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
	if o["checkExcel"] != nil {
		if p.action != "" {
			cli("--checkExcel cannot be combined with %s", p.action)
		}
		for _, k := range slices.Sorted(maps.Keys(o)) {
			if k != "checkExcel" && k != "dataDir" && k != "help" && k != "version" {
				cli("--checkExcel cannot be combined with --%s", k)
			}
		}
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
	for _, k := range []string{"out", "codeDir", "binDir"} {
		if o[k] == nil {
			continue
		}
		v := o.val(k, "")
		if len(o[k]) != 1 || strings.TrimSpace(v) == "" || p.action != "" || len(codes) == 0 && !exportBin ||
			k == "codeDir" && len(codes) != 1 || k == "binDir" && !exportBin {
			panic(M{"category": "cli", "code": "error.cli.invalid_output_option", "option": "--" + k, "value": v, "message": "Invalid output option --" + k})
		}
		if k == "out" {
			continue
		}
		key, target := "outputDataDir", "bin"
		if k == "codeDir" {
			key, target = "outputCodeDir", codes[0]
		}
		if p.x(target, key, "") != "" {
			cli("Conflicting --%s and -x %s", k, key)
		}
		p.extra[key] = v
	}
	if o["codeOnly"] != nil && p.x("bin", "outputDataDir", "") != "" {
		cli("--codeOnly conflicts with outputDataDir")
	}
	o["codeTarget"] = codes
	if exportBin {
		o["dataTarget"] = []string{"bin"}
	}
}
