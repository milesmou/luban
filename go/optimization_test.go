package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestStrictDefinitions(t *testing.T) {
	for _, tc := range []struct{ typ, val, code string }{
		{"int??", "1", "error.def.field.invalid_type"},
		{"int!?", "1", "error.def.field.invalid_type"},
		{"int?!", "1", "error.def.field.invalid_type"},
		{"int!!", "1", "error.def.field.invalid_type"},
		{"int#range=[1..5]#range=[0..10]", "8", "error.schema.duplicate_attr"},
		{"int!#not-default=1", "8", "error.schema.invalid_attribute"},
		{"list<int>!", "", "error.validator.not_default"},
		{"map<string:int>!", "", "error.validator.not_default"},
		{"set<int>!", "", "error.validator.not_default"},
		{"list<int>!", "0", ""},
		{"map<float:int>", "0=1|-0=2", "error.data.parse_failed"},
		{"set<double>", "0|-0", "error.data.parse_failed"},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			fixture(t, "##var,id,x\n##type,int,"+tc.typ+"\n,1,"+tc.val+"\n")
			if _, _, code := runCode(t); code != tc.code {
				t.Fatalf("got %s want %s", code, tc.code)
			}
		})
	}
}
func TestInvalidIndex(t *testing.T) {
	for _, idx := range []string{"", "id+", "id||code", "id|id", "id+id", "|code", "id|"} {
		t.Run(idx, func(t *testing.T) {
			fixture(t, "##list#index="+idx+",id,code\n##type,int,string\n,1,A\n")
			if _, _, c := runCode(t, "-c", "ts", "--dryRun"); c != "error.schema.invalid_index" {
				t.Fatal(c)
			}
		})
	}
}
func TestIndexNames(t *testing.T) {
	fixture(t, "##list#index=id+code|id_code,id,code,id_code\n##type,int,string,string\n,1,A,B\n")
	for _, lang := range codeTargets {
		if _, _, c := runCode(t, "-c", lang, "--dryRun"); c != "error.codegen.index_name_conflict" {
			t.Fatal(lang, c)
		}
	}
}
func TestSignedZero(t *testing.T) {
	fixture(t, "##var,id\n##type,float\n,-0\n")
	for _, id := range []string{"0", "-0"} {
		if out, _, _ := runCode(t, "get", "Item", id, "--count"); out != "{\"count\":1}" {
			t.Fatal(out)
		}
	}
	for _, body := range []string{"##var,id\n##type,float\n,0\n,-0\n", "##list#index=id+k,id,k\n##type,double,int\n,0,1\n,-0,1\n"} {
		check(os.WriteFile("Data/Item.csv", []byte(body), 0644))
		if _, _, c := runCode(t, "-c", "js", "--dryRun"); c != "error.data.duplicate_key" {
			t.Fatal(c)
		}
	}
}
func TestLocalRefPriority(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1\n")
	for _, dir := range []string{"A", "Z"} {
		check(os.Mkdir("Data/"+dir, 0755))
		check(os.WriteFile("Data/"+dir+"/Item.csv", []byte("##var,id\n##type,int\n,2\n"), 0644))
		check(os.WriteFile("Data/"+dir+"/Shop.csv", []byte("##var,id,item\n##type,int,ref<Item>\n,9,2\n"), 0644))
		if out, _, c := runCode(t, "refs", dir+".Item", "2"); c != "" || !strings.Contains(out, dir+".Shop") {
			t.Fatal(out, c)
		}
	}
}
func TestBinReuseScope(t *testing.T) {
	fixture(t, "##var,id,price\n##type,int,int\n,1,20\n")
	check(os.WriteFile("Data/Shop.csv", []byte("##var,id\n##type,int\n,1\n"), 0644))
	parse([]string{"--bin"}).run()
	for _, tc := range []struct {
		body   string
		reused int
	}{
		{"##var,id,price\n##type,int,int\n##,Key,Price\n,1,20\n#note,,\n", 2},
		{"##var,id,price\n##type,int,float\n,1,20\n", 1},
		{"##var,id,price\n##type,int,float\n,1,30\n", 1},
	} {
		check(os.WriteFile("Data/Item.csv", []byte(tc.body), 0644))
		stats := parse([]string{"-c", "ts", "--manager", "Custom"}).run().(M)
		if stats["reused"] != tc.reused {
			t.Fatal(stats)
		}
	}
}

func BenchmarkQuery(b *testing.B) {
	b.Chdir(b.TempDir())
	var body strings.Builder
	body.WriteString("##var,id,price,quality,items\n##type,int,int#range=[0..100],string#set=COMMON|RARE,list<int>\n")
	for i := 1; i <= 10000; i++ {
		fmt.Fprintf(&body, ",%d,10,COMMON,1|2|3\n", i)
	}
	check(os.WriteFile("Item.csv", []byte(body.String()), 0644))
	for _, args := range [][]string{{"get", "Item", "1"}, {"get", "Item", "--limit", "1"}, {"get", "Item", "--where", "quality=COMMON", "--count"}} {
		b.Run(strings.Join(args, "_"), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				parse(args).run()
			}
		})
	}
}

// An invalid definition must fail through a structured diagnostic, never a Go panic.
func FuzzDefinition(f *testing.F) {
	for _, seed := range [][3]string{
		{"map<string:list<int>#sep=;>", "id|x", "a:1;2"},
		{"map<string:vec2>", "id", "a=1;2|b=0;0"},
		{"list<vec3>", "id", "1:2:3"},
		{"int#range=[1..9]", "id+", "3"},
		{"int!?", "id||x", "null"},
		{"string#regex=^[0-9]+$", "id", "1"},
		{"list<map<string:int>#sep=;>", "id", "a:1|b:2"},
	} {
		f.Add(seed[0], seed[1], seed[2])
	}
	f.Fuzz(func(t *testing.T, typ, index, value string) {
		if len(typ)+len(index)+len(value) > 4096 {
			t.Skip()
		}
		defer func() {
			if v := recover(); v != nil {
				e, ok := v.(M)
				if errors, ok := e["errors"].([]M); ok && len(errors) > 0 {
					e = errors[0]
				}
				if !ok || e["code"] == nil || e["category"] == "runtime" {
					t.Fatalf("unstructured failure: %v", v)
				}
			}
		}()
		p := parse(nil)
		p.sheets["Test.csv"] = &sheet{file: "Test.csv", rows: [][]string{
			{"##list#index=" + index, "id", "x"}, {"##type", "int", typ}, {"", "1", value},
		}}
		p.schema()
		p.validate(nil)
		p.code("ts")
	})
}

func BenchmarkLargeTables(b *testing.B) {
	b.Chdir(b.TempDir())
	b.Setenv("LOCALAPPDATA", b.TempDir())
	b.Setenv("XDG_CACHE_HOME", b.TempDir())
	check(os.Mkdir("Data", 0755))
	var items, shops strings.Builder
	items.WriteString("##var,id,price\n##type,int,int\n")
	shops.WriteString("##var,id,item\n##type,int,ref<Item>\n")
	for i := 1; i <= 100000; i++ {
		fmt.Fprintf(&items, ",%d,50\n", i)
		fmt.Fprintf(&shops, ",%d,%d\n", i, i)
	}
	check(os.WriteFile("Data/Item.csv", []byte(items.String()), 0644))
	check(os.WriteFile("Data/Shop.csv", []byte(shops.String()), 0644))
	for _, args := range [][]string{{"get", "Item", "1", "5", "50000", "100000"}, {"refs", "Item", "1", "50000", "100000"}, {"--bin"}} {
		b.Run(args[0], func(b *testing.B) {
			parse(args).run()
			b.ReportAllocs()
			for b.Loop() {
				parse(args).run()
			}
		})
	}
}
