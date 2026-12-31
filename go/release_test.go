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
	check(os.MkdirAll("Gen/client/bin", 0755))
	path := manifestPath(absolute("Gen/client/bin"))
	legacy := manifest{Target: "bin", Files: map[string]string{}}
	// Even an old manifest claiming ownership cannot make a source removable.
	for _, name := range []string{"_source.CSV", "_original.XLSX"} {
		file := filepath.Join("Gen/client/bin", name)
		save(file, []byte("untouched"))
		legacy.Files[name] = hash(existing(file))
	}
	save(path, encode(legacy))
	stats := parse([]string{"-d", "bin", "-t", "c"}).run().(M)
	if stats["created"] != 1 || stats["deleted"] != 0 {
		t.Fatal(stats)
	}
	for name := range legacy.Files {
		if string(existing(filepath.Join("Gen/client/bin", name))) != "untouched" {
			t.Fatal(name)
		}
	}
	args := []string{"-d", "bin", "-t", "s", "--binDir", "Gen/client/bin"}
	reject(t, "output", args...)
	check(os.Remove("Gen/client/bin/tbitem.bin"))
	parse(args).run()
}

func TestInferredKeys(t *testing.T) {
	fixture(t, "##var,id\n##type,ref<ZoneID>\n,east")
	save("Data/ZoneID.csv", []byte("##var,id\n##type,ref<code@Zone>\n,east"))
	save("Data/Zone.csv", []byte("##list#index=code,code\n##type,string\n,east"))
	save("Data/Use.csv", []byte("##var,id,key,other,kv\n##type,int,ref<Item>,ref<Item?>,map<string:string>#kvsep==\n,1,east,,a:b=c"))
	parse([]string{"-d", "bin"}).run()
	before := existing("Gen/all/bin/tbuse.bin")
	save("Data/Use.csv", []byte("##var,id,key,other,kv\n##type,int,string#ref=Item,string#ref=Item?,map<string:string>#kvsep==\n,1,east,,a:b=c"))
	parse([]string{"-d", "bin"}).run()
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
