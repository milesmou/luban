package main

import (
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
