package main

import "strings"

const maxErrors = 50

// Recover only localized input errors. Schema and internal failures must abort.
func (p *project) capture(fn func()) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			e, yes := r.(M)
			if !yes || e["category"] != "data" && e["category"] != "validation" {
				panic(r)
			}
			if len(p.issues) == maxErrors {
				panic(M{"version": 1, "ok": false, "exitCode": 1, "errors": p.issues, "truncated": true})
			}
			p.issues = append(p.issues, e)
		}
	}()
	fn()
	return true
}
func (d *dtype) explain(e M, code string) {
	e["expectedType"] = d.kind
	hint := "Use a value of type " + d.kind
	switch code {
	case "duplicate_key":
		hint = "Use a unique key"
	case "map":
		hint = "Provide alternating key and value entries for map fields"
	case "number":
		hint = "Use a finite numeric value"
	case "ref":
		e["expected"] = d.attrs[code]
		hint = "Use an existing key in the referenced table"
	case "range", "size", "regex", "not-default":
		e["expected"] = d.attrs[code]
		hint = "Check the " + code + " constraint"
	case "set":
		e["expected"] = strings.Split(d.attrs[code], ",")
		hint = "Use one of the allowed values"
	case "parse_failed":
		switch d.kind {
		case "byte", "short", "int", "long":
			hint = "Enter an integer within the supported range"
		case "datetime":
			hint = "Use yyyy-M-d or yyyy-M-d HH:mm:ss (UTC+8)"
		case "bool":
			hint = "Use true or false"
		case "vec2":
			hint = "Use x,y (two numbers)"
		case "vec3":
			hint = "Use x,y,z (three numbers)"
		}
	}
	e["hint"] = hint
}
