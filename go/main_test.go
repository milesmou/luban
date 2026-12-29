package main

import (
	"bytes"
	"encoding/binary"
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
		{0, 4, "00"}, {127, 4, "7f"}, {128, 4, "8080"},
		{16384, 4, "c04000"}, {1 << 21, 4, "e0200000"}, {1 << 28, 4, "f010000000"},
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
	check(os.WriteFile("Data/Item.csv", []byte(body), 0644))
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
			t.Fatalf("expected %s for %v, got %v", category, args, v)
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
	check(os.Rename("Data/Item.csv", "Data/battle/Item.csv"))
	parse([]string{"-c", "cs", "ts"}).run()
	for name, needles := range map[string][]string{
		"cs/Schema.cs": {"namespace cfg.battle", "new battle.TbItem", "public sealed class ByteBuf"},
		"ts/schema.ts": {"export namespace battle"},
	} {
		b, err := os.ReadFile(filepath.Join("Gen", "all", name))
		check(err)
		for _, needle := range needles {
			if !strings.Contains(string(b), needle) {
				t.Errorf("%s missing %s", name, needle)
			}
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
	reject(t, "cli", "-g", "c")
	reject(t, "cli", "--group", "c,s")
	fixture(t, "##var#group=e,id\n##type,int\n,1")
	reject(t, "schema")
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

func TestBinTargetsAndUnifiedLF(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,128\n")
	parse([]string{"-c", "cs", "ts", "js", "gd"}).run()
	for _, name := range []string{"cs/Schema.cs", "ts/schema.ts", "js/schema.js", "gd/schema.gd"} {
		b, err := os.ReadFile("Gen/all/" + name)
		check(err)
		if !strings.Contains(string(b), "ByteBuf") || strings.Contains(string(b), "JsonElement") {
			t.Fatal(name)
		}
		if bytes.Contains(b, []byte("\r")) {
			t.Fatalf("%s contains CR line endings", name)
		}
	}
	csEntries, err := os.ReadDir("Gen/all/cs")
	check(err)
	if len(csEntries) != 1 || csEntries[0].Name() != "Schema.cs" {
		t.Fatalf("expected single Schema.cs in Gen/all/cs, got %d entries", len(csEntries))
	}
	schemaCS, err := os.ReadFile("Gen/all/cs/Schema.cs")
	check(err)
	cs := string(schemaCS)
	if strings.Contains(cs, "unsafe") || strings.Contains(cs, "using Luban;") {
		t.Fatalf("unexpected unsafe or Luban namespace in Schema.cs:\n%s", cs)
	}
	if !strings.Contains(cs, "System.Func<string, byte[]>") {
		t.Fatalf("missing byte[] loader overload in Schema.cs:\n%s", cs)
	}
	if strings.Contains(cs, "BeanBase") || strings.Contains(cs, "GetTypeId") {
		t.Fatalf("unexpected BeanBase/GetTypeId in Schema.cs:\n%s", cs)
	}
	parse([]string{"-c", "cs", "-x", "cs.outputFile=GameConfig.cs", "outputCodeDir=Gen/custom/cs"}).run()
	if _, err := os.Stat("Gen/custom/cs/GameConfig.cs"); err != nil {
		t.Fatalf("expected custom cs.outputFile GameConfig.cs: %v", err)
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

func TestRemovedOptionsAndTargets(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1\n")
	for _, lang := range codeTargets {
		reject(t, "other", "-c", "cs", lang+"-json")
	}
	reject(t, "other", "-d", "bin", "json")
	for _, args := range [][]string{
		{"-v"}, {"--verbose"},
		{"-i", "dev"}, {"--includeTag", "dev"},
		{"-e", "live"}, {"--excludeTag", "live"},
		{"-g", "c"}, {"--group", "c"},
		{"-o", "TbItem"}, {"--outputTable", "TbItem"},
		{"--defineGroup", "c,s"},
		{"--dataVersion", "1.0"},
		{"--variant", "default=en"},
		{"-c", "cs", "-x", "cs.vector=godot"},
	} {
		reject(t, "cli", args...)
	}
	for _, arg := range []string{
		"json.outputDataDir=Gen/json", "json.compact=false", "compact=false", "json.fileExt=txt",
		"fileEncoding=utf8", "ts.fileEncoding=utf-16le",
		"lineEnding=crlf", "code.lineEnding=lf",
		"dataExporter=null", "outputSaver=null", "bin.outputSaver=null",
		"outputSaver.cleanUpOutputDir=false", "outputSaver.bin.cleanUpOutputDir=false",
		"pathValidator.rootDir=.",
		"filePattern=#(.*)", "sheetPattern=(.*)", "tableNamespaceFormat={0}",
		"tableNameFormat=Tb{0}", "valueTypeNameFormat=T{0}",
		"tableImporter.tableNameFormat=Tb{0}", "tableImporter.valueTypeNameFormat=T{0}",
	} {
		reject(t, "cli", "-c", "gd", "-x", arg)
	}
	if _, err := os.Stat("Gen"); !os.IsNotExist(err) {
		t.Fatal("invalid options wrote files")
	}
}

func TestRemovedMetaTablesAndNestedSyntax(t *testing.T) {
	for _, meta := range []string{"__tables__.csv", "__beans__.csv", "__enums__.csv"} {
		t.Run(meta, func(t *testing.T) {
			fixture(t, "##var,id\n##type,int\n,1\n")
			check(os.WriteFile(filepath.Join("Data", meta), []byte("##var,full_name\n,X\n"), 0644))
			reject(t, "schema")
		})
	}
	for _, bad := range []string{
		"##var,id,title,title@en\n##type,int,string,string\n,1,a,b\n",
		"##var,id,[gift,gift]\n##type,int,int,\n,1,1,2\n",
		"##var,id,*items\n##type,int,list,int\n,1,1\n",
		"##column#mode=one,##type,\nid,int,1\n",
		"##var#column,##type,\nid,int,1\n",
		"##var#mode=one,id\n##type,int\n,1\n",
		"##var#mode=list,id\n##type,int\n,1\n",
		"##var#output=goods,id\n##type,int\n,1\n",
		"##var#grp=c,id\n##type,int\n,1\n",
		"##var#index=a+b,a,b\n##type,int,int\n,1,2\n",
		"##global#mode=one,##type,\nid,int,1\n",
		"##global#index=id,##type,\nid,int,1\n",
		"##var,id,arr\n##type,int,\"array,int\"\n,1,\"1,2\"\n",
		"##var,id,arr\n##type,int,\"(list#sep=|),int\"\n,1,1|2\n",
		"##var,id,arr\n##type,int,list<list<int>>\n,1,1|2\n",
		"##var,id,arr\n##type,int,list<int>?\n,1,1|2\n",
		"##var,id,val\n##type,int,int&comment=Amount\n,1,2\n",
		"##var,id\n##type,int\n##comment,说明\n,1\n",
		"\"##list#index=a,b\",a,b\n##type,int,int\n,1,2\n",
		"\"##var#group=c,s\",id\n##type,int\n,1\n",
		"##var,id,x\n##type,int,byte\n,1,1\n",
		"##var,id,x\n##type,int,short\n,1,1\n",
	} {
		fixture(t, bad)
		reject(t, "schema")
	}
	// Column A of data rows only permits empty or '#' comment markers.
	fixture(t, "##var,id\n##type,int\n#comment,999\ndev,1\n")
	reject(t, "data")
}

func TestGlobalVerticalTable(t *testing.T) {
	fixture(t, "##global,##type,##group,##,\nmax_level,int#range=[1..99],,等级上限,80\nsecret,string,s,密钥,abc\n")
	parse([]string{"-t", "client", "-d", "bin"}).run()
	b, err := os.ReadFile("Gen/client/bin/tbitem.bin")
	check(err)
	if fmt.Sprintf("%x", b) != "0150" {
		t.Fatalf("unexpected client global bin %x", b)
	}
}

func TestVec2AndVec3(t *testing.T) {
	fixture(t, "##var,id,pos,offset,opt,path,tag\n##type,int,vec2,vec3,vec2?,list<vec2>,string#set=A|B\n,1,1.5:2.5,1:-2.5:3,,0:0|3:4,A\n,2,,0:0:0,5:6,,B\n")
	got := string(encode(parse([]string{"get", "Item", "1"}).run()))
	wantJSON := `[{"id":1,"pos":{"x":1.5,"y":2.5},"offset":{"x":1,"y":-2.5,"z":3},"path":[{"x":0,"y":0},{"x":3,"y":4}],"tag":"A"}]`
	if got != wantJSON {
		t.Fatalf("unexpected vec query:\nwant: %s\ngot:  %s", wantJSON, got)
	}

	// Verify exact binary layout for vec2 / vec3 / vec2?.
	parse([]string{"-c", "cs", "ts", "js", "gd"}).run()
	binData, err := os.ReadFile("Gen/all/bin/tbitem.bin")
	check(err)
	var expected buffer
	expected.size(2)
	expected.number(1, 4)
	check(binary.Write(&expected, binary.LittleEndian, [5]float32{1.5, 2.5, 1, -2.5, 3}))
	expected.flag(false)
	expected.size(2)
	check(binary.Write(&expected, binary.LittleEndian, [4]float32{0, 0, 3, 4}))
	expected.size(1)
	expected.WriteString("A")
	expected.number(2, 4)
	check(binary.Write(&expected, binary.LittleEndian, [5]float32{0, 0, 0, 0, 0}))
	expected.flag(true)
	check(binary.Write(&expected, binary.LittleEndian, [2]float32{5, 6}))
	expected.size(0)
	expected.size(1)
	expected.WriteString("B")
	if !bytes.Equal(binData, expected.Bytes()) {
		t.Fatalf("binary vec mismatch:\nwant: %x\ngot:  %x", expected.Bytes(), binData)
	}

	// Default C# uses System.Numerics.Vector2/3 in single-file Schema.cs.
	csDotnet, err := os.ReadFile("Gen/all/cs/Schema.cs")
	check(err)
	if !strings.Contains(string(csDotnet), "global::System.Numerics.Vector2 pos;") ||
		!strings.Contains(string(csDotnet), "global::System.Numerics.Vector3 offset;") ||
		!strings.Contains(string(csDotnet), "global::System.Numerics.Vector2? opt;") {
		t.Fatalf("unexpected dotnet C# vector code:\n%s", csDotnet)
	}

	// Unity C# mode uses UnityEngine.Vector2/3.
	parse([]string{"-c", "cs", "-x", "cs.vector=unity", "outputCodeDir=Gen/unity/cs"}).run()
	csUnity, err := os.ReadFile("Gen/unity/cs/Schema.cs")
	check(err)
	if !strings.Contains(string(csUnity), "global::UnityEngine.Vector2 pos;") ||
		!strings.Contains(string(csUnity), "new global::UnityEngine.Vector3(src.ReadFloat(), src.ReadFloat(), src.ReadFloat())") ||
		!strings.Contains(string(csUnity), "global::UnityEngine.Vector2? opt;") {
		t.Fatalf("unexpected unity C# vector code:\n%s", csUnity)
	}

	// TS emits Vector2/Vector3 and string#set literal union.
	tsCode, err := os.ReadFile("Gen/all/ts/schema.ts")
	check(err)
	if !strings.Contains(string(tsCode), "export interface Vector2") ||
		!strings.Contains(string(tsCode), "readonly pos: Vector2") ||
		!strings.Contains(string(tsCode), `readonly tag: ("A" | "B")`) {
		t.Fatalf("unexpected TS vector/set code:\n%s", tsCode)
	}

	// GDScript emits native read_vec2 / read_vec3.
	gdCode, err := os.ReadFile("Gen/all/gd/schema.gd")
	check(err)
	if !strings.Contains(string(gdCode), "func read_vec2() -> Vector2:") ||
		!strings.Contains(string(gdCode), "self.pos = src.read_vec2()") ||
		!strings.Contains(string(gdCode), "self.offset = src.read_vec3()") {
		t.Fatalf("unexpected GD vector code:\n%s", gdCode)
	}

	// Validation rejections on vec2/vec3.
	reject(t, "cli", "get", "Item", "--where", "pos=1:2")
	for _, bad := range []string{
		"##var,id,pos\n##type,int,vec2\n,1,1\n",
		"##var,id,pos\n##type,int,vec2\n,1,1:2:3\n",
		"##var,id,pos\n##type,int,vec2\n,1,NaN:0\n",
		"##var,id,pos\n##type,int,vec2!\n,1,0:0\n",
		"##var,pos,id\n##type,vec2,int\n,1:2,1\n",
	} {
		fixture(t, bad)
		category := "data"
		if strings.Contains(bad, "vec2!") {
			category = "validation"
		} else if strings.HasPrefix(bad, "##var,pos") {
			category = "schema"
		}
		reject(t, category)
	}
}

func TestBuiltinTypeCollisions(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1\n")
	for _, lang := range codeTargets {
		reject(t, "codegen", "-c", lang, "--manager", "ByteBuf")
	}
	reject(t, "codegen", "-c", "ts", "--manager", "Vector2")
	reject(t, "codegen", "-c", "ts", "--manager", "Vector3")
}

func TestRefsValidationAndNoCodeRefGeneration(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1\n")
	check(os.WriteFile("Data/Word-v2.csv", []byte("##var,key,val\n##type,string,string\n,hi,hello\n"), 0644))
	check(os.WriteFile("Data/#User.csv", []byte("##var,id,item,word\n##type,int,int?#ref=TbItem,string?#ref=TbWord\n,1,null,null\n,2,1,hi\n"), 0644))
	check(os.WriteFile("Data/Score.csv", []byte("##list#index=uid+stage,uid,stage,pts\n##type,int,int,int\n,1,2,100\n"), 0644))
	check(os.WriteFile("Data/Global.csv", []byte("##global,##type,\nlimit,int,5\nitem,int#ref=TbItem,1\n"), 0644))
	parse([]string{"-c", "cs", "ts", "js", "gd"}).run()

	schemaCS, err := os.ReadFile("Gen/all/cs/Schema.cs")
	check(err)
	cs := string(schemaCS)
	if strings.Contains(cs, "_Ref") || strings.Contains(cs, "ResolveRef") {
		t.Fatalf("unexpected _Ref or ResolveRef in C#:\n%s", cs)
	}
	if !strings.Contains(cs, "public partial class TbWord") {
		t.Fatalf("expected #Word-v2.csv to map to TbWord:\n%s", cs)
	}
	schemaTS, err := os.ReadFile("Gen/all/ts/schema.ts")
	check(err)
	if strings.Contains(string(schemaTS), "_ref") || strings.Contains(string(schemaTS), "resolve(tables") {
		t.Fatalf("unexpected _ref or resolve in TS:\n%s", schemaTS)
	}
	schemaJS, err := os.ReadFile("Gen/all/js/schema.js")
	check(err)
	if !strings.Contains(string(schemaJS), "static getTableNames()") || strings.Contains(string(schemaJS), "_ref") {
		t.Fatalf("unexpected JS output")
	}
	schemaGD, err := os.ReadFile("Gen/all/gd/schema.gd")
	check(err)
	gd := string(schemaGD)
	if !strings.Contains(gd, "func get_item(k0, k1): return by_key.get(JSON.stringify([k0, k1]))") {
		t.Fatalf("missing composite list index in GDScript:\n%s", gd)
	}
	if !strings.Contains(gd, "if rows.size() != 1:") {
		t.Fatalf("missing singleton size check in GDScript:\n%s", gd)
	}
	// #ref validation and refs query remain active.
	refs := string(encode(parse([]string{"refs", "Item", "1"}).run()))
	if !strings.Contains(refs, `"TbUser"`) || !strings.Contains(refs, `"TbGlobal"`) {
		t.Fatalf("expected refs query to include TbUser and TbGlobal, got %s", refs)
	}
}

func TestManifestInUserCacheAndSelfHeal(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1\n")
	check(os.WriteFile("Data/Shop.csv", []byte("##var,id\n##type,int\n,10\n"), 0644))
	first := parse([]string{"-d", "bin"}).run().(M)
	if first["created"] != 2 {
		t.Fatalf("expected 2 created, got %v", first)
	}
	entries, err := os.ReadDir("Gen/all/bin")
	check(err)
	if len(entries) != 2 {
		t.Fatalf("unexpected files in output dir: %d", len(entries))
	}
	mpath := manifestPath(absolute("Gen/all/bin"))
	if _, err := os.Stat(mpath); err != nil {
		t.Fatalf("expected manifest in user cache: %v", err)
	}
	second := parse([]string{"-d", "bin"}).run().(M)
	if second["reused"] != 2 || second["updated"] != 0 {
		t.Fatalf("expected full reuse, got %v", second)
	}
	check(os.WriteFile("Data/Item.csv", []byte("##var,id\n##type,int\n,2\n"), 0644))
	third := parse([]string{"-d", "bin"}).run().(M)
	if third["reused"] != 1 || third["updated"] != 1 {
		t.Fatalf("expected 1 reused and 1 updated, got %v", third)
	}
	// Corrupted cache manifest should self-heal gracefully.
	check(os.WriteFile(mpath, []byte("{corrupt"), 0644))
	healed := parse([]string{"-d", "bin"}).run().(M)
	if healed["unchanged"] != 2 {
		t.Fatalf("expected self-heal unchanged=2, got %v", healed)
	}
	// Switching target on the same custom output dir should also self-heal.
	parse([]string{"-c", "ts", "-x", "outputCodeDir=shared"}).run()
	parse([]string{"-c", "js", "-x", "outputCodeDir=shared"}).run()
	if _, err := os.Stat("shared/schema.js"); err != nil {
		t.Fatalf("expected schema.js after switching target: %v", err)
	}
}

func TestCrossMachineOverwrite(t *testing.T) {
	fixture(t, "##var,id\n##type,int\n,1\n")
	parse([]string{"-c", "cs", "ts", "js", "gd"}).run()
	otherCache := t.TempDir()
	t.Setenv("LOCALAPPDATA", otherCache)
	t.Setenv("XDG_CACHE_HOME", otherCache)
	t.Setenv("HOME", otherCache)
	check(os.WriteFile("Data/Item.csv", []byte("##var,id,name\n##type,int,string\n,2,hi\n"), 0644))
	res := parse([]string{"-c", "cs", "ts", "js", "gd"}).run().(M)
	if res["updated"].(int) == 0 {
		t.Fatalf("expected updates across machines, got %v", res)
	}
	check(os.WriteFile("Gen/all/cs/Schema.cs", []byte("// handwritten\n"), 0644))
	reject(t, "output", "-c", "cs")
}
