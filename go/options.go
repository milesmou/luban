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
	keys := []string{"outputCodeDir", "outputDataDir", "outputFile", "fileEncoding", "lineEnding", "dataExporter", "outputSaver", "cleanUpOutputDir", "outputSaver.cleanUpOutputDir", "bin.fileExt", "pathValidator.rootDir", "code.lineEnding"}
	for _, k := range []string{"filePattern", "sheetPattern", "tableNamespaceFormat", "tableNameFormat", "valueTypeNameFormat"} {
		keys = append(keys, k, "tableImporter."+k)
	}
	for _, target := range append(codeTargets, "bin") {
		keys = append(keys, target+".outputSaver", "outputSaver."+target+".cleanUpOutputDir")
		if target != "bin" {
			keys = append(keys, target+".fileEncoding")
		}
		if target == "bin" {
			keys = append(keys, target+".outputDataDir")
		} else {
			keys = append(keys, target+".outputCodeDir")
			if target != "cs" {
				keys = append(keys, target+".outputFile")
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(p.extra)) {
		if !slices.Contains(keys, k) {
			unknown("option", k)
		}
	}
}
func (p *project) addVariant(key, value string) {
	for _, k := range []string{key, "default"} {
		p.variantChoices[k] = unique(p.variantChoices[k], value)
	}
}
func (p *project) checkVariants() {
	for _, k := range slices.Sorted(maps.Keys(p.variants)) {
		choices, ok := p.variantChoices[k]
		if !ok {
			unknown("variant", k)
		}
		if v := p.variants[k]; !slices.Contains(choices, v) {
			invalidVariant(k, v, choices)
		}
	}
}
func (p *project) parseFilters() {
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

func invalidVariant(k, v string, choices []string) {
	panic(M{"category": "cli", "code": "error.cli.invalid_variant", "variant": k, "value": v, "expected": choices, "message": "Invalid variant " + k + "=" + v})
}
