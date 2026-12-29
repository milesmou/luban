package main

import (
	"encoding/csv"
	"os"
	"strings"
	"testing"
)

func runCode(t *testing.T, args ...string) (string, string, string) {
	t.Helper()
	var out string
	var cat, code string
	func() {
		defer func() {
			if v := recover(); v != nil {
				m, ok := v.(M)
				if !ok {
					t.Fatalf("unexpected panic %T: %v", v, v)
				}
				if errs, yes := m["errors"].([]M); yes && len(errs) > 0 {
					m = errs[0]
				}
				cat, _ = m["category"].(string)
				code, _ = m["code"].(string)
			}
		}()
		res := parse(args).run()
		out = string(encode(res))
	}()
	return out, cat, code
}

func csvFixture(t *testing.T, rows [][]string) {
	t.Helper()
	var b strings.Builder
	w := csv.NewWriter(&b)
	check(w.WriteAll(rows))
	cache := t.TempDir()
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HOME", cache)
	t.Chdir(t.TempDir())
	check(os.Mkdir("Data", 0755))
	check(os.WriteFile("Data/#Test.csv", []byte(b.String()), 0644))
}

func TestFieldParsingAndValidation(t *testing.T) {
	cases := []struct {
		kind     string
		val      string
		wantJSON string // non-empty when valid
		wantCode string // non-empty when invalid
	}{
		// Scalars & nullability
		{"int", "1.0", "", "error.data.parse_failed"},
		{"int", "0xff", `[{"id":1,"value":255}]`, ""},
		{"int", "", `[{"id":1,"value":0}]`, ""},
		{"int", "null", "", "error.data.parse_failed"},
		{"int?", "null", `[{"id":1}]`, ""},
		{"int?", "", `[{"id":1,"value":0}]`, ""},
		{"int?", "~", "", "error.data.parse_failed"},
		{"int?", "123", `[{"id":1,"value":123}]`, ""},
		{"int!", "0", "", "error.validator.not_default"},
		{"bool", "yes", `[{"id":1,"value":true}]`, ""},
		{"bool", "no", `[{"id":1,"value":false}]`, ""},
		{"bool", "2", "", "error.data.parse_failed"},
		{"bool", "1", `[{"id":1,"value":true}]`, ""},
		{"bool", "True", `[{"id":1,"value":true}]`, ""},
		{"byte", "-1", "", "error.data.parse_failed"},
		{"byte", "0xFF", "", "error.data.parse_failed"},
		{"byte", "255", `[{"id":1,"value":255}]`, ""},
		{"short", "0xffff", "", "error.data.parse_failed"},
		{"long", "9007199254740992", "", "error.data.parse_failed"},
		{"float", "1.2", `[{"id":1,"value":1.2}]`, ""},
		{"string", "null", "", "error.data.parse_failed"},
		{"string", `""`, `[{"id":1,"value":""}]`, ""},
		{"string", "A中文🌛<&>", `[{"id":1,"value":"A中文🌛<&>"}]`, ""},
		{"string?", "null", `[{"id":1}]`, ""},
		{"string?", "", `[{"id":1}]`, ""},
		{"string!", "", "", "error.validator.not_default"},

		// Datetime (fixed UTC+8)
		{"datetime", "0", "", "error.data.parse_failed"},
		{"datetime", "2026-01-01", `[{"id":1,"value":1767196800}]`, ""},
		{"datetime", "2026-1-1 00:00:00", `[{"id":1,"value":1767196800}]`, ""},
		{"datetime", "44600", "", "error.data.parse_failed"},
		{"datetime", "2025-12-15 13:30", `[{"id":1,"value":1765776600}]`, ""},
		{"datetime", "2025-1-1 1", "", "error.data.parse_failed"},
		{"datetime", "2025-1-1 00:00:00.5", "", "error.data.parse_failed"},
		{"datetime", "0000-01-01", "", "error.data.parse_failed"},
		{"datetime", "2024-02-29 23:59:59", `[{"id":1,"value":1709222399}]`, ""},
		{"datetime", "2023-02-29", "", "error.data.parse_failed"},
		{"datetime", "2025/01/01", "", "error.data.parse_failed"},

		// #range
		{"int#range=[1,3]", "4", "", "error.validator.range.out_of_range"},
		{"int#range=(,5]", "1", `[{"id":1,"value":1}]`, ""},
		{"int#range=3", "1", "", "error.validator.range.out_of_range"},
		{"int#range=[1,5]", "abc", "", "error.data.parse_failed"},
		{"int#range=[1.5,3]", "2", "", "error.validator.range.invalid"},
		{"int#range=[1, 3]", "2", `[{"id":1,"value":2}]`, ""},
		{"int#range=[3,]", "2", "", "error.validator.range.out_of_range"},
		{"float#range=[0,0.1]", "0.1", `[{"id":1,"value":0.1}]`, ""},
		{"string#range=[1,2]", "1", "", "error.validator.range.unsupported_type"},

		// #set
		{"int#set=1;2", "2", "", "error.validator.set.invalid"},
		{"int#set=1,2", "3", "", "error.validator.set.not_in_set"},
		{"int#set=01, 2", "1", `[{"id":1,"value":1}]`, ""},
		{"int#set=1.0", "1", "", "error.validator.set.invalid"},
		{"string#set=a;b", "a", "", "error.validator.set.not_in_set"},
		{"bool#set=true", "true", "", "error.validator.set.unsupported_type"},
		{"float#set=1", "1", "", "error.validator.set.unsupported_type"},

		// #regex (Go RE2)
		{"string#regex=^[a-z]+$", "ab", `[{"id":1,"value":"ab"}]`, ""},
		{"string#regex=^[a-z]+$", "1", "", "error.validator.regex.mismatch"},
		{"string#regex=^.$", "🌛", `[{"id":1,"value":"🌛"}]`, ""},
		{"string#regex=^..$", "🌛", "", "error.validator.regex.mismatch"},
		{"string#regex=^🌛$", "🌛", `[{"id":1,"value":"🌛"}]`, ""},
		{`string#regex=^\\p{L}+$`, "汉字", `[{"id":1,"value":"汉字"}]`, ""},
		{"string#regex=[", "1", "", "error.validator.regex.invalid"},
		{"string#regex=^(?=a)ab$", "ab", "", "error.validator.regex.invalid"},
		{"string#regex=(?<=foo)bar", "foobar", "", "error.validator.regex.invalid"},
		{`string#regex=^([a-z]+)\\1$`, "abcabc", "", "error.validator.regex.invalid"},
		{`string#regex=^(?<a>ab)\\k<a>$`, "abab", "", "error.validator.regex.invalid"},
		{"int#regex=1", "1", "", "error.validator.regex.unsupported_type"},

		// #size & containers
		{"list,int", "1,2", "", "error.data.parse_failed"},
		{"list,int", "1|2", "", "error.data.parse_failed"},
		{"list#sep=|,int", "1|2", `[{"id":1,"value":[1,2]}]`, ""},
		{"(list#sep=|),int", "1||2", `[{"id":1,"value":[1,2]}]`, ""},
		{"(list#sep=|),int", "1|2|", `[{"id":1,"value":[1,2]}]`, ""},
		{"(list#sep=|#size=3),int", "1|2", "", "error.validator.size.mismatch"},
		{"(list#size=[1, 3]#sep=|),int", "1|2", `[{"id":1,"value":[1,2]}]`, ""},
		{"(map#sep=|),int,string", "1|x|1|y", "", "error.data.parse_failed"},
		{"(map#sep=|),int,string", "1|x|2|z", `[{"id":1,"value":[[1,"x"],[2,"z"]]}]`, ""},
		{"(set#sep=|),int", "1|1", "", "error.data.parse_failed"},
		{"array,int", "1,2", "", "error.def.field.invalid_type"},
		{"int#size=1", "1", "", "error.validator.size.unsupported_type"},
		{"string#size=1", "a", "", "error.validator.size.unsupported_type"},

		// #ref
		{"int#ref=TbTest", "1", `[{"id":1,"value":1}]`, ""},
		{"int#ref=TbTest", "2", "", "error.validator.ref.not_found"},
		{"int#ref=TbTest?", "0", `[{"id":1,"value":0}]`, ""},
		{"int#ref=TbMissing", "1", "", "error.validator.ref.missing"},
		{"int#ref=TbTest,TbTest", "1", "", "error.validator.ref.invalid"},
		{"string#ref=TbTest", "1", "", "error.validator.ref.type_mismatch_map_key"},

		// Unknown validator / type
		{"string#foo=1", "a", "", "error.validator.unknown"},
		{"bad", "1", "", "error.def.field.invalid_type"},
		{"", "1", "", "error.schema.title_type_missing"},
	}

	for _, tc := range cases {
		t.Run(tc.kind+"/"+tc.val, func(t *testing.T) {
			csvFixture(t, [][]string{
				{"##var", "id", "value"},
				{"##type", "int", tc.kind},
				{"", "1", tc.val},
			})
			got, _, code := runCode(t, "get", "Test")
			if tc.wantCode != "" {
				if code != tc.wantCode {
					t.Fatalf("want error %s, got code=%q json=%s", tc.wantCode, code, got)
				}
				return
			}
			if code != "" || got != tc.wantJSON {
				t.Fatalf("want json %s, got code=%q json=%s", tc.wantJSON, code, got)
			}
		})
	}
}

func TestNestedContainersAndBinary(t *testing.T) {
	fixture(t, "##var,id,grid,groups,pairs\n##type,int,\"(list#sep=|),(list#sep=:),int\",\"(map#sep=|),string,(list#sep=:),int\",\"(list#sep=|),(map#sep=:),string,int\"\n,1,1:2|3:4,a|1:2|b|3:4,a:1|b:2\n")
	got, _, code := runCode(t, "get", "Item")
	want := `[{"id":1,"grid":[[1,2],[3,4]],"groups":[["a",[1,2]],["b",[3,4]]],"pairs":[[["a",1]],[["b",2]]]}]`
	if code != "" || got != want {
		t.Fatalf("want %s, got code=%q json=%s", want, code, got)
	}
	parse([]string{"-d", "bin"}).run()
	b, err := os.ReadFile("Gen/all/bin/tbitem.bin")
	check(err)
	if len(b) == 0 {
		t.Fatal("empty nested bin output")
	}
}

func TestGroupVisibilityAndRef(t *testing.T) {
	fixture(t, "##var#group=s,id\n##type,int\n,1\n")
	check(os.WriteFile("Data/#User.csv", []byte("##var,id,target\n##type,int,int#ref=TbItem\n##group,,s\n,1,1\n"), 0644))
	got, _, code := runCode(t, "info", "User", "-t", "client")
	if code != "" || !strings.Contains(got, `"TbUser"`) {
		t.Fatalf("expected server-only field ref to pass client check, got code=%q json=%s", code, got)
	}
	check(os.WriteFile("Data/#User.csv", []byte("##var,id,target\n##type,int,int#ref=TbItem\n##group,,\n,1,1\n"), 0644))
	_, _, code = runCode(t, "info", "User", "-t", "client")
	if code != "error.validator.ref.not_exported" {
		t.Fatalf("expected error.validator.ref.not_exported, got %q", code)
	}
}

func TestSingletonMapRefRejectedAndListIndexRefAllowed(t *testing.T) {
	fixture(t, "##global,##type,\ncodes,\"(map#sep=|),int,string\",1|a\n")
	check(os.WriteFile("Data/#User.csv", []byte("##var,id,code\n##type,int,int#ref=codes@TbItem\n,1,1\n"), 0644))
	_, _, code := runCode(t, "get", "User")
	if code != "error.validator.ref.singleton_unsupported" {
		t.Fatalf("expected error.validator.ref.singleton_unsupported, got %q", code)
	}

	fixture(t, "##list#index=code,id,code\n##type,int,string\n,1,east\n")
	check(os.WriteFile("Data/#User.csv", []byte("##var,id,zone\n##type,int,string#ref=code@TbItem\n,1,east\n"), 0644))
	got, _, code := runCode(t, "get", "User")
	if code != "" || got != `[{"id":1,"zone":"east"}]` {
		t.Fatalf("expected list index ref to succeed, got code=%q json=%s", code, got)
	}
	check(os.WriteFile("Data/#User.csv", []byte("##var,id,zone\n##type,int,string#ref=code@TbItem\n,1,west\n"), 0644))
	_, _, code = runCode(t, "get", "User")
	if code != "error.validator.ref.not_found" {
		t.Fatalf("expected error.validator.ref.not_found, got %q", code)
	}
}

func TestRowMarkerAndKeywordChecks(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n#skip,999\n,1\n")
	got, _, code := runCode(t, "get", "Item")
	if code != "" || got != `[{"id":1}]` {
		t.Fatalf("expected '#' comment row skipped, got code=%q json=%s", code, got)
	}
	fixture(t, "##var,id\n##type,int\ndev,1\n")
	func() {
		defer func() {
			m := recover().(M)["errors"].([]M)[0]
			if m["category"] != "data" || m["code"] != "error.data.invalid_row_marker" || m["hint"] == "" {
				t.Fatalf("expected invalid_row_marker with hint, got %v", m)
			}
		}()
		parse([]string{"get", "Item"}).run()
	}()
	// Container validation error should not have a trailing comma in value.
	fixture(t, "##var,id,arr\n##type,int,\"(list#sep=|#size=3),int\"\n,1,1|2\n")
	func() {
		defer func() {
			m := recover().(M)["errors"].([]M)[0]
			if m["value"] != "[1,2]" {
				t.Fatalf("expected clean container value [1,2], got %v", m["value"])
			}
		}()
		parse([]string{"get", "Item"}).run()
	}()
	// Invalid field type should return a single structured error (not an extra codeless runtime error).
	fixture(t, "##var,id,x\n##type,int,badtype\n,1,1\n")
	func() {
		defer func() {
			m := recover().(M)
			if m["code"] != "error.def.field.invalid_type" || m["field"] != "x" || m["errors"] != nil {
				t.Fatalf("expected single structured invalid_type error, got %v", m)
			}
		}()
		parse([]string{"get", "Item"}).run()
	}()

	// Language reserved keywords
	for _, tc := range []struct {
		field string
		lang  string
	}{
		{"number", "ts"},
		{"class", "cs"},
		{"class", "js"},
		{"class", "gd"},
	} {
		fixture(t, "##var,id,"+tc.field+"\n##type,int,int\n,1,1\n")
		_, cat, code := runCode(t, "-c", tc.lang, "--dryRun")
		if cat != "codegen" || code != "error.codegen.field_preserved_keyword" {
			t.Fatalf("%s/%s: expected field_preserved_keyword, got cat=%q code=%q", tc.lang, tc.field, cat, code)
		}
	}
}
