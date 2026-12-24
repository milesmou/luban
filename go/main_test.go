package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCompactNumbers(t *testing.T) {
	for _, test := range []struct {
		v     int64
		width int
		wire  string
	}{
		{0, 4, "00"}, {127, 4, "7f"}, {128, 4, "8080"}, {16383, 2, "bfff"}, {16384, 2, "ff4000"},
		{-32768, 2, "ff8000"}, {16384, 4, "c04000"}, {1 << 21, 4, "e0200000"}, {1 << 28, 4, "f010000000"},
		{-1, 4, "f0ffffffff"}, {-1, 8, "ffffffffffffffffff"},
		{1 << 35, 8, "f80800000000"}, {1 << 42, 8, "fc040000000000"}, {1 << 49, 8, "fe02000000000000"},
	} {
		var w buffer
		w.number(test.v, test.width)
		if got := fmt.Sprintf("%x", w.Bytes()); got != test.wire {
			t.Errorf("%d/%d: want %s, got %s", test.v, test.width, test.wire, got)
		}
	}
}

func fixture(t *testing.T, body string) {
	t.Helper()
	cache := t.TempDir()
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HOME", cache)
	t.Chdir(t.TempDir())
	check(os.Mkdir("Data", 0755))
	check(os.WriteFile("Data/#Item.csv", []byte(body), 0644))
}
func reject(t *testing.T, category string, args ...string) {
	t.Helper()
	defer func() {
		v := recover()
		m, ok := v.(M)
		if errs, yes := m["errors"].([]M); yes && len(errs) > 0 {
			m = errs[0]
		}
		if !ok || m["category"] != category {
			t.Fatalf("expected %s, got %v", category, v)
		}
	}()
	parse(args).run()
}
func TestLimits(t *testing.T) {
	for _, n := range []string{"9007199254740992", "-9007199254740992"} {
		t.Run(n, func(t *testing.T) {
			fixture(t, "##var,id\n##type,long\n,"+n)
			reject(t, "data", "-d", "bin")
			if _, err := os.Stat("Gen"); !os.IsNotExist(err) {
				t.Fatal("invalid data wrote files")
			}
		})
	}
}
func TestPreflight(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1")
	reject(t, "output", "-c", "gd", "-x", "bin.outputDataDir=out", "gd.outputCodeDir=out/nested")
	if _, err := os.Stat("out"); !os.IsNotExist(err) {
		t.Fatal("partial output")
	}
	check(os.Mkdir("out", 0755))
	save(manifestPath(absolute("out")), []byte("{\"target\":\"bin\",\"files\":{\"../manual.txt\":\"x\"}}"))
	reject(t, "output", "-d", "bin", "-x", "outputDataDir=out")
}
func TestNestedNamespace(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1")
	check(os.Mkdir("Data/battle", 0755))
	check(os.Rename("Data/#Item.csv", "Data/battle/#Item.csv"))
	parse([]string{"-c", "cs", "ts"}).run()
	for name, needle := range map[string]string{"cs/battle/TbItem.cs": "namespace cfg.battle", "cs/Tables.cs": "new battle.TbItem", "ts/schema.ts": "export namespace battle"} {
		b, err := os.ReadFile(filepath.Join("Gen", "all", name))
		check(err)
		if !strings.Contains(string(b), needle) {
			t.Errorf("%s missing %s", name, needle)
		}
	}
}
func TestGroups(t *testing.T) {
	fixture(t, "##var,id,price\n##type,int,int\n##group,,s\n,1,42")
	for target, want := range map[string]string{"client": "0101", "server": "01012a"} {
		parse([]string{"-t", target, "-d", "bin"}).run()
		b, err := os.ReadFile(filepath.Join("Gen", target, "bin", "tbitem.bin"))
		check(err)
		if fmt.Sprintf("%x", b) != want {
			t.Errorf("%s got %x", target, b)
		}
	}
	reject(t, "schema", "-g", "unknown")
}

func TestFixedOffset(t *testing.T) {
	fixture(t, "##var,id,at\n##type,int,datetime\n,1,1990-07-01 08:00:00\n,2,2026-01-01 00:00:00")
	for _, args := range [][]string{{"--timeZone", "UTC"}, {"--timeZone=Asia/Shanghai"}} {
		reject(t, "cli", args...)
	}
	if strings.Contains(help, "--timeZone") {
		t.Fatal("obsolete timezone option in help")
	}
	// China observed DST in July 1990. Fixed UTC+8 must still give midnight UTC.
	want := time.Date(1990, 7, 1, 0, 0, 0, 0, time.UTC).Unix()
	for _, tz := range []string{"UTC", "America/New_York"} {
		t.Setenv("TZ", tz)
		parse([]string{"-d", "bin"}).run()
		var buf buffer
		for _, n := range []int64{2, 1, want, 2, 1767196800} {
			buf.number(n, 8)
		}
		data, err := os.ReadFile("Gen/all/bin/tbitem.bin")
		check(err)
		if string(data) != buf.String() {
			t.Fatalf("unexpected binary dates %x", data)
		}
	}
}

func TestBinTargets(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,128\n")
	parse([]string{"-c", "cs", "ts", "js", "gd"}).run()
	for _, name := range []string{"cs/Tables.cs", "ts/schema.ts", "js/schema.js", "gd/schema.gd"} {
		b, err := os.ReadFile("Gen/all/" + name)
		check(err)
		if !strings.Contains(string(b), "ByteBuf") || strings.Contains(string(b), "JsonElement") {
			t.Fatal(name)
		}
	}
	b, err := os.ReadFile("Gen/all/bin/tbitem.bin")
	check(err)
	if string(b) != "\x01\x80\x80" {
		t.Fatalf("unexpected Bin payload %x", b)
	}
	if _, err := os.Stat("Gen/all/json"); !os.IsNotExist(err) {
		t.Fatal("unexpected JSON output")
	}
}

func TestRemovedJSONTargets(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1\n")
	for _, lang := range codeTargets {
		reject(t, "other", "-c", "cs", lang+"-json")
	}
	reject(t, "other", "-d", "bin", "json")
	for _, arg := range []string{"json.outputDataDir=Gen/json", "json.compact=false", "compact=false", "json.fileExt=txt", "json.fileEncoding=utf8", "data.lineEnding=lf", "gd-json.outputCodeDir=Gen/gd"} {
		reject(t, "cli", "-c", "gd", "-x", arg)
	}
	if _, err := os.Stat("Gen"); !os.IsNotExist(err) {
		t.Fatal("invalid options wrote files")
	}
}

func TestGodotByteBufConflict(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1\n")
	check(os.Rename("Data/#Item.csv", "Data/#ByteBuf.csv"))
	reject(t, "codegen", "-c", "gd", "-x", "valueTypeNameFormat={0}")
}

func TestManifestInUserCache(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1\n")
	check(os.WriteFile("Data/#Shop.csv", []byte("##var,id\n##type,int\n,10\n"), 0644))
	first := parse([]string{"-d", "bin"}).run().(M)
	if first["created"] != 2 {
		t.Fatalf("expected 2 created, got %v", first)
	}
	entries, err := os.ReadDir("Gen/all/bin")
	check(err)
	if len(entries) != 2 {
		t.Fatalf("unexpected files in output dir: %d", len(entries))
	}
	dataEntries, err := os.ReadDir("Data")
	check(err)
	if len(dataEntries) != 2 {
		t.Fatalf("unexpected files in data dir: %d", len(dataEntries))
	}
	if _, err := os.Stat(manifestPath(absolute("Gen/all/bin"))); err != nil {
		t.Fatalf("expected manifest in user cache: %v", err)
	}
	second := parse([]string{"-d", "bin"}).run().(M)
	if second["reused"] != 2 || second["updated"] != 0 {
		t.Fatalf("expected full reuse, got %v", second)
	}
	check(os.WriteFile("Data/#Item.csv", []byte("##var,id\n##type,int\n,2\n"), 0644))
	third := parse([]string{"-d", "bin"}).run().(M)
	if third["reused"] != 1 || third["updated"] != 1 {
		t.Fatalf("expected 1 reused and 1 updated, got %v", third)
	}
}

func TestCrossMachineOverwrite(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1\n")
	parse([]string{"-c", "cs", "ts", "js", "gd"}).run()
	// Simulate another machine with an empty user cache pulling Gen/ from Git.
	otherCache := t.TempDir()
	t.Setenv("LOCALAPPDATA", otherCache)
	t.Setenv("XDG_CACHE_HOME", otherCache)
	t.Setenv("HOME", otherCache)
	check(os.WriteFile("Data/#Item.csv", []byte("##var,id,name\n##type,int,string\n,2,hi\n"), 0644))
	res := parse([]string{"-c", "cs", "ts", "js", "gd"}).run().(M)
	if res["updated"].(int) == 0 {
		t.Fatalf("expected updates across machines, got %v", res)
	}
	// Unmanaged handwritten code file without <auto-generated> must still be protected.
	check(os.WriteFile("Gen/all/cs/Tables.cs", []byte("// handwritten\n"), 0644))
	reject(t, "output", "-c", "cs")
}
