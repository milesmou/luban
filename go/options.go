package main

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

var codeFormats = map[string]string{"cs": "bin", "ts": "bin", "js": "bin", "cs-json": "json", "ts-json": "json", "js-json": "json", "gd": "json"}

func nearest(name string, options []string) string {
	best, limit := "", min(4, len(name)/3+2)
	for _, s := range options {
		if len(s) > len(name)+limit || len(name) > len(s)+limit {
			continue
		}
		// Prefer a single adjacent transposition over unrelated two-edit names.
		if len(name) == len(s) && name != s {
			i := 0
			for name[i] == s[i] {
				i++
			}
			if i+1 < len(s) && name[i] == s[i+1] && name[i+1] == s[i] && name[i+2:] == s[i+2:] {
				return s
			}
		}
		row := make([]int, len(s)+1)
		for j := range row {
			row[j] = j
		}
		for i := 0; i < len(name); i++ {
			prev := row[0]
			row[0] = i + 1
			for j := 1; j <= len(s); j++ {
				cost := 0
				if name[i] != s[j-1] {
					cost = 1
				}
				prev, row[j] = row[j], min(prev+cost, row[j]+1, row[j-1]+1)
			}
		}
		if d := row[len(s)]; d < limit || d == limit && best != "" && s < best {
			best, limit = s, d
		}
	}
	return best
}
func unknown(kind, name string, choices []string) {
	e := M{"category": "cli", "code": "error.cli.unknown_" + kind, "message": "Unknown " + kind + ": " + name, kind: name}
	if s := nearest(name, choices); s != "" {
		e["suggestion"] = s
	}
	panic(e)
}
func unknownTarget(name string, code bool) {
	kind, choices := "data", []string{"bin", "json"}
	if code {
		kind = "code"
		choices = slices.Sorted(maps.Keys(codeFormats))
	}
	e := M{"category": "other", "code": "error.behaviour.not_exists", "message": "Unknown " + kind + " target: " + name, "target": name, "expected": choices}
	suggestion := map[string]string{"cs-bin": "cs", "typescript-bin": "ts", "javascript-bin": "js", "cs-dotnet-json": "cs-json", "typescript-json": "ts-json", "javascript-json": "js-json", "gdscript-json": "gd"}[name]
	if suggestion == "" {
		suggestion = nearest(name, choices)
	}
	if name == "schema-json" {
		suggestion = "luban schema"
	}
	if suggestion != "" {
		e["suggestion"] = suggestion
	}
	panic(e)
}

func (p *project) checkExtras() {
	if len(p.extra) == 0 {
		return
	}
	keys := []string{"outputCodeDir", "outputDataDir", "outputFile", "fileEncoding", "lineEnding", "dataExporter", "outputSaver", "cleanUpOutputDir", "outputSaver.cleanUpOutputDir", "bin.fileExt", "json.fileExt", "compact", "json.compact", "pathValidator.rootDir", "code.lineEnding", "data.lineEnding"}
	for _, k := range []string{"filePattern", "sheetPattern", "tableNamespaceFormat", "tableNameFormat", "valueTypeNameFormat"} {
		keys = append(keys, k, "tableImporter."+k)
	}
	for _, target := range append(slices.Sorted(maps.Keys(codeFormats)), "json", "bin") {
		keys = append(keys, target+".outputSaver", "outputSaver."+target+".cleanUpOutputDir")
		if target != "bin" {
			keys = append(keys, target+".fileEncoding")
		}
		if target == "bin" || target == "json" {
			keys = append(keys, target+".outputDataDir")
		} else {
			keys = append(keys, target+".outputCodeDir")
			if target != "cs" && target != "cs-json" {
				keys = append(keys, target+".outputFile")
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(p.extra)) {
		if !slices.Contains(keys, k) {
			unknown("option", k, keys)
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
			unknown("variant", k, slices.Sorted(maps.Keys(p.variantChoices)))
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
	panic(M{"category": "cli", "code": "error.cli.invalid_variant", "variant": k, "value": v, "expected": choices, "message": "Invalid variant " + k + "=" + v, "suggestion": nearest(v, choices)})
}
