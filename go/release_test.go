package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSourceProtectionAndGroupReset(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1")
	check(os.Rename("Data/Item.csv", "Item.csv"))
	check(os.Remove("Data"))
	check(os.MkdirAll("Gen/c/bin", 0755))
	path := manifestPath(absolute("Gen/c/bin"))
	legacy := manifest{Target: "bin", Files: map[string]string{}}
	// Even an old manifest claiming ownership cannot make a source removable.
	for _, name := range []string{"_source.CSV", "_original.XLSX"} {
		file := filepath.Join("Gen/c/bin", name)
		save(file, []byte("untouched"))
		legacy.Files[name] = hash(existing(file))
	}
	save(path, encode(legacy))
	stats := parse([]string{"--bin", "-t", "c"}).run().(M)
	if stats["created"] != 1 || stats["deleted"] != 0 {
		t.Fatal(stats)
	}
	for name := range legacy.Files {
		if string(existing(filepath.Join("Gen/c/bin", name))) != "untouched" {
			t.Fatal(name)
		}
	}
	args := []string{"--bin", "-t", "s", "--binDir", "Gen/c/bin"}
	reject(t, "output", args...)
	check(os.Remove("Gen/c/bin/tbitem.bin"))
	parse(args).run()
}

func TestInferredKeys(t *testing.T) {
	fixture(t, "##var,id\n##type,ref<ZoneID>\n,east")
	save("Data/ZoneID.csv", []byte("##var,id\n##type,ref<code@Zone>\n,east"))
	save("Data/Zone.csv", []byte("##list#index=code,code\n##type,string\n,east"))
	save("Data/Use.csv", []byte("##var,id,key,other,kv\n##type,int,ref<Item:string>,ref<Item>?,map<string:string>\n,1,east,,a:b=c"))
	parse([]string{"--bin"}).run()
	before := existing("Gen/all/bin/tbuse.bin")
	save("Data/Use.csv", []byte("##var,id,key,other,kv\n##type,int,ref<Item>,ref<Item>?,map<string:string>\n,1,east,,a:b=c"))
	parse([]string{"--bin"}).run()
	if !bytes.Equal(before, existing("Gen/all/bin/tbuse.bin")) {
		t.Fatal("ref shorthand changed wire format")
	}
}

func TestFormatRequiresValidProject(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1")
	save("Data/Shop.csv", []byte("##var,id,item\n##type,int,ref<Item>\n,1,2"))
	reject(t, "validation", "format")
	if b := existing("Data/Item.csv"); string(b) != "##var,id\n##type,int\n,1" {
		t.Fatal("format wrote before validation")
	}
	save("Data/Shop.csv", []byte("##global,##type,\nvalue,int,1,extra"))
	reject(t, "data", "format")
}

func TestV2QueryAndCSV(t *testing.T) {
	fixture(t, "##var,id,price,counts\n##type,float,float,map<string:int>\n,-1.5,1.5,zone:boss=10\n")
	got, _, code := runCode(t, "get", "Item", "-1.50", "--where", "price=1.50")
	if code != "" || got != `[{"id":-1.5,"price":1.5,"counts":[["zone:boss",10]]}]` {
		t.Fatal(got, code)
	}
	for _, args := range [][]string{{"get", "Item", "not-a-number"}, {"get", "Item", "--where", "id=abc"}, {"info", "TbItem"}, {"list", "--manager", "Game"}, {"-t", "c", "-t", "all"}, {"-c", "ts", "--bin"}, {"--checkExcel"}, {"-d", "bin"}, {"-x", "outputFile=bad"}, {"--fieldNaming", "language"}} {
		reject(t, "cli", args...)
	}
	for _, typ := range []string{"int#ref=Item", "map<int:int>#kvsep=:", "ref<Item?>", "int#sep=;", "list<int>#sep=;;", "int#not-default"} {
		save("Data/Item.csv", []byte("##var,id,v\n##type,int,"+typ+"\n"))
		if _, _, code := runCode(t); code == "" {
			t.Fatal(typ)
		}
	}
	save("Data/Item.csv", []byte("\ufeff##var,id,,name\n##type,int,,string\n,1,LOST,A\n"))
	for _, args := range [][]string{nil, {"format"}, {"--bin"}, {"get", "Item"}} {
		if _, _, code := runCode(t, args...); code != "error.data.missing_header" {
			t.Fatal(args, code)
		}
	}
	if _, _, code := runCode(t, "excel"); code != "error.excel.missing_header" {
		t.Fatal(code)
	}
	save("Data/Item.csv", []byte("\ufeff##var,id, note \n##type,int,string\n,1,text\n"))
	if _, _, code := runCode(t, "excel"); code != "error.excel.header_whitespace" {
		t.Fatal(code)
	}
}

func TestV2ProtectFiles(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1\n")
	reject(t, "output", "--bin", "--binDir", "Data/More")
	file := "Gen/all/bin/tbitem.txt"
	save(file, []byte("handwritten"))
	reject(t, "output", "--bin", "--ext", "txt")
	if string(existing(file)) != "handwritten" {
		t.Fatal("unmanaged file overwritten")
	}
	check(os.Remove(file))
	parse([]string{"--bin", "--ext", "txt"}).run()
	save(file, []byte("edited"))
	reject(t, "output", "--bin", "--ext", "txt", "--dryRun")
	stats := parse([]string{"--bin"}).run().(M)
	if stats["deleted"] != 0 || string(existing(file)) != "edited" {
		t.Fatal(stats)
	}
}

func TestV2MultilineAndTypedCycle(t *testing.T) {
	fixture(t, "##var,id,text,more\n##type,ref<Other:int>,string,string\n\n,0,\"a\nb\",\" \u00e9 \"\n")
	save("Data/Other.csv", []byte("##var,id\n##type,ref<Item>\n,0\n"))
	for range 2 {
		got, _, code := runCode(t, "get", "Item", "0")
		if code != "" || got != `[{"id":0,"text":"a\nb","more":" é "}]` {
			t.Fatal(got, code)
		}
		parse([]string{"format"}).run()
	}
}
