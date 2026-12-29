"""Run with Python 3, .NET 10, Node, tsc and Godot 4 against a published Luban."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

repo = Path(__file__).resolve().parents[2]
exe = Path(sys.argv[1]).resolve()


def run(*args):
    subprocess.run(args, cwd=root, check=True)


def write(path, body):
    dest = root / path
    dest.parent.mkdir(parents=True, exist_ok=True)
    dest.write_text(body, encoding="utf-8")


def generate():
    write("Data/#Item.csv", "##var,id,price\n##type,int,int\n,1,21\n")
    write("Data/#Shop.csv", "##var,id,item\n##type,int,int#ref=TbItem\n,1,1\n")
    write("Data/#Alpha.csv", "##var,id,beta\n##type,int,int#ref=TbBeta\n,1,1\n")
    write("Data/#Beta.csv", "##var,id,alpha\n##type,int,int#ref=TbAlpha\n,1,1\n")
    write("Data/#Order.csv", "##var,id,shop\n##type,int,int#ref=TbShop\n,1,1\n")
    base = [exe, "--dataDir", "Data", "-t", "all"]
    schema = json.loads(subprocess.check_output([exe, "schema", "--dataDir", "Data", "-t", "all"], cwd=root))
    assert schema["version"] == 2 and schema["target"] == "all"
    assert "TbItem" in {t["name"] for t in schema["tables"]}
    run(*base)
    for lang in ["cs", "ts", "js", "gd"]:
        run(*base, "-c", lang, "-d", "bin", "-x", f"outputCodeDir={lang}/gen",
            "-x", f"outputDataDir={lang}/data")


def check_defaults():
    def call(*args, status=0, cwd=root):
        result = subprocess.run([exe, *args], cwd=cwd, capture_output=True)
        assert result.returncode == status, result
        return result

    gen = root / "Gen"
    validation = call()
    assert not validation.stderr and len(validation.stdout.splitlines()) == 1
    stats = json.loads(validation.stdout)
    assert stats["ok"] and stats["tables"] == stats["records"] == 5
    preview = json.loads(call("-c", "ts", "--dryRun").stdout)
    assert preview["dryRun"] and preview["created"] == 6
    assert len(preview["changes"]) == 6 and all(c["action"] == "create" for c in preview["changes"])
    assert json.loads(call("schema").stdout)["tables"]
    assert not gen.exists()
    for args in [("-c", "schema-json"), ("--codeTarget", "ts", "schema-json")]:
        failure = call(*args, status=1)
        assert not failure.stdout
        error = json.loads(failure.stderr)["errors"][0]
        assert error["code"] == "error.behaviour.not_exists" and "suggestion" not in error
        assert not gen.exists()
    call("-c", "ts")
    assert (gen / "all/ts/schema.ts").exists()
    assert (gen / "all/bin/tbitem.bin").read_bytes() == (root / "cs/data/tbitem.bin").read_bytes()
    stats = json.loads(call("-c", "ts").stdout)
    assert stats["reused"] == 5 and stats["unchanged"] == 6 and stats["created"] == 0
    call("-t", "client", "-c", "cs", "js", "gd")
    assert {p.name for p in (gen / "client").iterdir()} == {"cs", "js", "gd", "bin"}
    assert (gen / "client/bin/tbitem.bin").read_bytes() == (root / "gd/data/tbitem.bin").read_bytes()
    call("-t", "server", "-c", "cs", "-x", "outputCodeDir=codeonly")
    assert list((root / "codeonly").iterdir()) == [root / "codeonly/Schema.cs"] and not (gen / "server").exists()
    call("-t", "server", "-c", "cs", "-x", "outputCodeDir=codeonly", "outputDataDir=customData")
    assert (root / "customData/tbitem.bin").exists()
    call("-t", "../outside", "-d", "bin", status=1)
    assert not (root / "outside").exists()
    call("-d", "bin", "--dryRun", cwd=root / "Data")
    print("Defaults OK")


def check_agent():
    def invoke(*args, status=0):
        result = subprocess.run([exe, *args], cwd=root, capture_output=True)
        assert result.returncode == status, result
        if status:
            assert not result.stdout and len(result.stderr.splitlines()) == 1
            report = json.loads(result.stderr)
            assert not report["ok"]
            return report
        assert not result.stderr and len(result.stdout.splitlines()) == 1
        return result.stdout

    help_text = subprocess.run([exe, "--help"], cwd=root, capture_output=True, check=True).stderr
    assert b"--manager" in help_text and b"--where" in help_text and b"##global" in help_text
    # Removed flags must fail with a machine-readable CLI error.
    for flag in ["--dependencies", "-f", "--forceLoadTableDatas", "--incremental", "--incremental=false", "--strict",
                 "--errorFormat", "--locale", "--help-all", "--tableSchema", "--beanSchema", "--enumSchema",
                 "-v", "--verbose", "-i", "--includeTag", "-e", "--excludeTag",
                 "-o", "--outputTable", "--defineGroup", "--dataVersion", "--variant"]:
        assert flag.encode() not in help_text.split()
        error = invoke(flag, status=1)["errors"][0]
        assert error["category"] == "cli" and "Unknown option" in error["message"], error
    invoke()
    tables = json.loads(invoke("list"))
    assert len(tables) == 5
    assert {"name": "TbItem", "file": "#Item.csv", "key": "id"} in tables
    assert json.loads(invoke("info", "Item"))["fields"]["id"] == "int"
    deps = json.loads(invoke("info", "TbShop"))
    assert deps["dependencies"] == ["TbItem"] and deps["dependents"] == ["TbOrder"], deps
    assert deps["fields"]["item"] == "int#ref=TbItem"
    assert deps == json.loads(invoke("info", "Shop"))
    assert json.loads(invoke("get", "Item", "1")) == [{"id": 1, "price": 21}]
    assert invoke("get", "TbItem") == invoke("get", "Item", "1")
    assert not json.loads(invoke("get", "Item", "2"))
    schema = json.loads(invoke("schema"))
    assert {t["name"] for t in schema["tables"]} == {t["name"] for t in tables}
    assert "beans" not in schema and "enums" not in schema
    item = next(t for t in schema["tables"] if t["name"] == "TbItem")
    assert item["valueType"] == "TItem"
    assert [(f["name"], f["type"]) for f in item["fields"]] == [("id", "int"), ("price", "int")]
    for ns in ["blue", "red"]:
        write(f"Names/{ns}/#Item.csv", "##var,id\n##type,int\n,1\n")
    message = invoke("info", "Item", "--dataDir", "Names", status=1)["errors"][0]["message"]
    assert "blue.TbItem" in message and "red.TbItem" in message
    assert json.loads(invoke("info", "blue.Item", "--dataDir", "Names"))["name"] == "blue.TbItem"
    assert json.loads(invoke("get", "red.TbItem", "1", "--dataDir", "Names")) == [{"id": 1}]
    assert invoke("--dataDir", "Names", "-c", "cs", status=1)["errors"][0]["code"] == "error.def.table.duplicate_name"
    for arg in ["--invalid", "--describe", "get", "info"]:
        assert invoke(arg, status=1)["errors"][0]["category"] == "cli"
    args = ["-d", "bin", "-x", "outputDataDir=out"]
    invoke(*args, "--dryRun")
    assert not (root / "out").exists()
    write("out/manual.cs", "keep")
    invoke(*args)
    folder = root / "out"
    assert not (folder / ".luban-manifest.json").exists()
    before = {p: p.stat().st_mtime_ns for p in folder.iterdir()}
    assert json.loads(invoke(*args))["reused"] == 5
    assert all(p.stat().st_mtime_ns == m for p, m in before.items())
    # A change to one CSV should not invalidate the other tables.
    item = root / "Data/#Item.csv"
    original = item.read_bytes()
    item.write_bytes(original.replace(b"21", b"22"))
    run(exe, "--dataDir", "Data")
    changed = json.loads(invoke(*args))
    assert changed["reused"] == 4 and changed["updated"] == 1
    assert (folder / "tbitem.bin").read_bytes() != (root / "cs/data/tbitem.bin").read_bytes()
    item.write_bytes(original)
    run(exe, "--dataDir", "Data")
    # External updates to generated bin files (e.g. from Git) can be overwritten cleanly.
    write("out/tbitem.bin", "from-teammate")
    overwritten = json.loads(invoke(*args))
    assert overwritten["updated"] == 1 and overwritten["reused"] == 4
    assert (folder / "tbitem.bin").read_bytes() == (root / "cs/data/tbitem.bin").read_bytes()
    # Keep obsolete outputs when cleanUpOutputDir=false is specified.
    invoke(*args, "-x", "bin.fileExt=dat", "-x", "bin.cleanUpOutputDir=false")
    assert (folder / "tbshop.bin").exists() and (folder / "tbshop.dat").exists()
    preview = json.loads(invoke(*args, "-x", "bin.fileExt=dat", "--dryRun"))
    assert preview["deleted"] == 5
    invoke(*args, "-x", "bin.fileExt=dat")
    assert not (folder / "tbshop.bin").exists()
    assert not (folder / "tbitem.bin").exists()
    assert (folder / "manual.cs").read_text() == "keep"
    invoke("-d", "bin", "json", "-x", "outputDataDir=shared", status=1)
    assert not (root / "shared").exists()
    invoke("-d", "bin", "-x", "outputDataDir=Data", status=1)
    write("StringKey/#Words.csv", "##var,key,value\n##type,string,string\n,abc,hello\n")
    result = subprocess.run([exe, "get", "TbWords", "abc", "--dataDir", "StringKey"],
                            cwd=root, capture_output=True, check=True)
    assert json.loads(result.stdout)[0]["value"] == "hello"
    write("Escape/#Escape.csv", "##var#output=../escape,id\n##type,int\n,1\n")
    result = subprocess.run([exe, "--dataDir", "Escape", "-t", "all", "-d", "bin",
                             "-x", "outputDataDir=unsafe"], cwd=root, capture_output=True)
    assert result.returncode == 1 and json.loads(result.stderr)["errors"][0]["code"] == "error.schema.invalid_header_attr" and not (root / "escape.bin").exists()
    # Exercise all registered code targets together with isolated output directories.
    targets = ["cs", "ts", "js", "gd"]
    for removed in ["cs-json", "ts-json", "js-json", "gd-json", "schema-json", "cs-simple-json", "cs-newtonsoft-json", "cs-editor-json"]:
        assert removed.encode() not in help_text
        report = invoke("-c", removed, "-d", "bin", "-x", "outputCodeDir=obsolete/code",
                        "outputDataDir=obsolete/data", status=1)
        assert removed in json.dumps(report["errors"]), report
        assert not (root / "obsolete").exists()
    options = [f"{name}.outputCodeDir=multi/{name}" for name in targets]
    invoke("-c", *targets, "-x", *options, "bin.outputDataDir=multi/bin")
    for target in [*targets, "bin"]:
        assert not (root / "multi" / target / ".luban-manifest.json").exists()
        assert any((root / "multi" / target).iterdir())
    print("Agent OK")


def check_data_formats():
    base = [exe, "--dataDir", "Data", "-t", "all"]
    default_bin = (root / "cs/data/tbitem.bin").read_bytes()
    for target in ("ts", "js", "gd"):
        assert (root / target / "data/tbitem.bin").read_bytes() == default_bin
    for suffix in ("bytes", ".bytes", "dat"):
        run(*base, "-d", "bin", "-x", f"bin.fileExt={suffix}", "-x", "outputDataDir=custom")
        output = root / "custom" / ("tbitem." + suffix.lstrip("."))
        assert output.read_bytes() == default_bin
    for target in ("json", "bin-offset", "json2", "json-convert"):
        result = subprocess.run([*base, "-d", target, "-x", "outputDataDir=removed"], cwd=root, capture_output=True)
        assert result.returncode == 1 and target in result.stderr.decode("utf-8"), result


def check_diagnostics():
    write("Invalid/#Invalid.csv", '##var,id,price\n##type,int,"int#range=[1,99]"\n,1,100\n')
    result = subprocess.run([exe, "--dataDir", "Invalid"], cwd=root, capture_output=True)
    assert result.returncode == 1, result
    report = json.loads(result.stderr)
    err = report["errors"][0]
    assert err["file"] and err["fieldPath"] and (err["row"], err["column"], err["field"], err["value"]) == (3, 3, "price", "100"), report
    result = subprocess.run([exe, "--dataDir", "Invalid", "-d", "bin", "-x", "outputDataDir=bad"],
                            cwd=root, capture_output=True)
    assert result.returncode == 1 and not (root / "bad").exists()
    assert report["ok"] is False and report["errors"][0]["category"] == "validation", report
    for args in [[], ["-c", "cs"], ["-d", "bin"], ["get", "TbInvalid"],
                 ["-c", "cs", "-x", "outputCodeDir=codeonly"]]:
        result = subprocess.run([exe, *args], cwd=root / "Invalid", capture_output=True)
        assert result.returncode == 1 and not (root / "Invalid/Gen").exists(), result
        assert json.loads(result.stderr)["errors"][0]["category"] == "validation"
    assert not (root / "Invalid/codeonly").exists()
    for args in [["list"], ["schema"], ["info", "Invalid"]]:
        result = subprocess.run([exe, *args], cwd=root / "Invalid", capture_output=True, check=True)
        assert not result.stderr and json.loads(result.stdout)
    schema = json.loads(subprocess.check_output([exe, "schema", "--dataDir", "Invalid"], cwd=root))
    assert any(t["name"] == "TbInvalid" for t in schema["tables"])


def check_positions():
    def error(folder, *args):
        result = subprocess.run([exe, "--dataDir", folder, *args], cwd=root, capture_output=True)
        assert result.returncode == 1 and not result.stdout, result
        return json.loads(result.stderr)["errors"][0]

    write("Groups/#Item.csv", "##var,id\n##type,int\n,1\n")
    write("Groups/#Shop.csv", "##var#group=s,id,item_id\n##type,int,int#ref=TbItem\n##,ID,Item\n,1,9999\n")
    err = error("Groups", "-t", "client", "-c", "cs", "-x", "outputCodeDir=blocked")
    assert not (root / "blocked").exists()
    assert (err["row"], err["column"], err["field"], err["target"], err["value"]) == (4, 3, "item_id", "TbItem", "9999"), err
    write("Duplicate/#Item.csv", "##var,id\n##type,int\n,1\n,1\n")
    err = error("Duplicate")
    assert err["code"] == "error.data.duplicate_key" and (err["row"], err["column"]) == (4, 2), err
    write("Parse/#Item.csv", "##var,id\n##type,int\n,abc\n")
    err = error("Parse")
    assert (err["row"], err["column"], err["field"], err["value"]) == (3, 2, "id", "abc"), err
    write("Vertical/#Global.csv", '##global,##type,##,\nsize,"int#range=[1,5]",value,9\n')
    err = error("Vertical")
    assert (err["row"], err["column"]) == (2, 4), err
    write("Refs/#Item.csv", "##var,id\n##type,int\n,1\n")
    write("Refs/#Shop.csv", '##var,id,refs\n##type,int,"(list#sep=|),int#ref=TbItem"\n,1,1|3\n')
    err = error("Refs")
    assert err["fieldPath"].endswith(".refs[1]") and err["column"] == 3, err
    from openpyxl import Workbook
    book = Workbook()
    sheet = book.active
    sheet.title = "Level"
    sheet.append(["##var", "id", "exp"])
    sheet.append(["##type", "int", "int#range=[1,9]"])
    sheet.append(["##", "编号", "经验"])
    sheet.append([None, 1, 5])
    folder = root / "Sheets"
    folder.mkdir()
    for value, category in [(99, "validation"), ("oops", "data")]:
        sheet["C5"] = value
        sheet["B5"] = 2
        book.save(folder / "Tables.xlsx")
        err = error("Sheets")
        assert err["file"].endswith("Tables.xlsx") and err["category"] == category, err
        assert (err["sheet"], err["row"], err["column"], err["field"]) == ("Level", 5, 3, "exp"), err
    book.close()
    print("Positions OK")


def csharp():
    write("cs/Test.csproj", """<Project Sdk="Microsoft.NET.Sdk">
<PropertyGroup>
  <TargetFramework>net10.0</TargetFramework>
  <OutputType>Exe</OutputType>
</PropertyGroup>
</Project>""")
    write("cs/Program.cs", """
using System;
using System.IO;
using cfg;

void Check(bool ok) { if (!ok) throw new Exception("Failed table cache check"); }
int reads = 0;
bool fail = false;
byte[] ReadBytes(string file) {
    reads++;
    if (fail && file == "tbitem") throw new IOException();
    return File.ReadAllBytes($"cs/data/{file}.bin");
}
var eager = new Tables(ReadBytes);
Check(reads == 5 && eager.TbItem[eager.TbShop[eager.TbOrder[1].shop].item].price == 21);
var viaBuf = new Tables(f => new ByteBuf(File.ReadAllBytes($"cs/data/{f}.bin")));
Check(viaBuf.TbItem[1].price == 21);
reads = 0;
var t = new Tables(ReadBytes, lazy: true);
Check(reads == 0 && !t.IsLoaded("TbOrder"));
var first = t.TbOrder;
Check(first == t.Load("TbOrder") && reads == 1 && !t.IsLoaded("TbShop") && !t.IsLoaded("TbItem"));
Check(t.TbItem[t.TbShop[first[1].shop].item].price == 21 && reads == 3);
Check(t.TbAlpha[1].beta == 1 && t.TbBeta[1].alpha == 1 && reads == 5);
Check(t.Unload("TbItem") && !t.IsLoaded("TbItem") && t.IsLoaded("TbOrder") && t.IsLoaded("TbAlpha"));
Check(!t.Unload("TbItem"));
fail = true;
try { t.Load("TbItem"); throw new Exception(); } catch (IOException) { }
Check(!t.IsLoaded("TbItem") && t.IsLoaded("TbShop") && t.IsLoaded("TbAlpha"));
fail = false;
Check(t.TbItem[1].price == 21 && t.IsLoaded("TbItem"));
Check(t.Unload("TbBeta") && !t.IsLoaded("TbBeta") && t.IsLoaded("TbAlpha"));
t.UnloadAll();
Check(!t.IsLoaded("TbShop"));
reads = 0;
t.LoadAll();
t.LoadAll();
Check(reads == 5);
Console.WriteLine("C# OK");
""")
    run("dotnet", "run", "--project", "cs/Test.csproj")


def scripts():
    # Use the real writer at each variable-width integer boundary.
    values = [0, 127, 128, 16383, 16384, 2**21-1, 2**21, 2**28-1, 2**28,
              2**31-1, -2**31, 2**35-1, 2**35, 2**42-1, 2**42, 2**49-1,
              2**49, 2**53-1, -(2**53-1), -1]
    rows = ['##var,id,small,num,wide,flag,octet,ratio,cost,title,items',
            '##type,int,short,int,long,bool,byte,float,double,string,"(list#sep=|),int"']
    for i, v in enumerate(values):
        small = [127, 128, 16383, 16384, -32768, 32767][i % 6]
        num = v if -2**31 <= v < 2**31 else -1
        title = "Aé中文🌙" * 20 if i else ""
        rows.append(f",{i+1},{small},{num},{v},true,255,-1.25,3.125,{title},1|128|-2")
    write("Reader/#Probe.csv", "\n".join(rows) + "\n")
    write("Reader/#Score.csv", "##list#index=uid+stage,uid,stage,points\n"
                               "##type,int,int,int\n,1,2,200\n")
    base = [exe, "--dataDir", "Reader", "-t", "all"]
    run(*base)
    run(*base, "-c", "cs", "-x", "outputCodeDir=cs/probe", "outputDataDir=cs/probeData")
    write("cs/Probe.csproj", """<Project Sdk="Microsoft.NET.Sdk">
<PropertyGroup>
  <TargetFramework>net10.0</TargetFramework>
  <OutputType>Exe</OutputType>
  <EnableDefaultCompileItems>false</EnableDefaultCompileItems>
</PropertyGroup>
<ItemGroup><Compile Include="ProbeProgram.cs;probe/**/*.cs"/></ItemGroup>
</Project>""")
    vals_cs = ", ".join(f"{v}L" for v in values)
    write("cs/ProbeProgram.cs", f"""
using System;
using System.IO;
using System.Linq;
using cfg;

long[] values = new long[] {{ {vals_cs} }};
short[] smalls = new short[] {{ 127, 128, 16383, 16384, -32768, 32767 }};
var tables = new Tables(f => File.ReadAllBytes($"cs/probeData/{{f}}.bin"));
if (tables.TbScore.Get(1, 2).points != 200) throw new Exception("score mismatch");
for (int i = 0; i < values.Length; i++) {{
    var row = tables.TbProbe.Get(i + 1);
    long v = values[i];
    int wantNum = (v >= int.MinValue && v <= int.MaxValue) ? (int)v : -1;
    string wantTitle = i == 0 ? "" : string.Concat(Enumerable.Repeat("Aé中文🌙", 20));
    if (row.small != smalls[i % 6] || row.num != wantNum || row.wide != v || !row.flag ||
        row.octet != 255 || row.ratio != -1.25f || row.cost != 3.125 || row.title != wantTitle ||
        row.items.Count != 3 || row.items[0] != 1 || row.items[1] != 128 || row.items[2] != -2)
        throw new Exception($"C# ByteBuf boundary mismatch at {{i}}: wide={{row.wide}}");
}}
Console.WriteLine("C# ByteBuf OK");
""")
    run("dotnet", "run", "--project", "cs/Probe.csproj")
    run(*base, "-c", "gd", "-x", "outputCodeDir=gd/probe", "outputDataDir=gd/probeData")
    for lang in ("ts", "js"):
        run(*base, "-c", lang, "-d", "bin", "-x", f"outputCodeDir={lang}/probe",
            "-x", f"outputDataDir={lang}/probeData")
    write("ts/readonly.ts", """
import { TbItem } from "./gen/schema"
import { TbScore } from "./probe/schema"
export function checkTypes(table: TbItem, scores: TbScore) {
    // @ts-expect-error The public map has no mutators.
    table.getDataMap().clear()
    // @ts-expect-error The public list has no mutators.
    table.getDataList().pop()
    // @ts-expect-error List-mode tables also expose a read-only container.
    scores.getDataList().splice(0, 1)
}
""")
    run(shutil.which("tsc.cmd") or "tsc", "--strict", "--target", "ES2017", "--lib", "ES2017",
        "--module", "commonjs", "ts/readonly.ts", "ts/probe/schema.ts")
    write("js/package.json", '{"type":"module"}')
    write("test.mjs", """
import assert from 'node:assert/strict';
import fs from 'node:fs';
globalThis.TextDecoder = globalThis.TextEncoder = globalThis.Buffer = undefined;
for (const lang of ['js', 'ts']) {
    const {Tables, ByteBuf} = await import('./' + lang + '/gen/schema.js');
    assert.deepEqual(Tables.getTableNames().sort(), ['tbalpha', 'tbbeta', 'tbitem', 'tborder', 'tbshop']);
    const probe = await import('./' + lang + '/probe/schema.js');
    const values = """ + str(values) + """;
    const raw = fs.readFileSync(lang + '/probeData/tbprobe.bin');
    const storage = new Uint8Array(raw.length + 10);
    storage.set(raw, 3);
    const input = new probe.ByteBuf(storage.subarray(3, 3 + raw.length));
    const tables = new probe.Tables(file => file === 'tbprobe'
        ? input : new probe.ByteBuf(fs.readFileSync(lang + '/probeData/' + file + '.bin')));
    const table = tables.TbProbe;
    assert.equal(tables.TbScore.get(1, 2).points, 200);
    if (lang === 'ts') {
        assert.throws(() => tables.TbScore.getDataList().pop(), TypeError);
    }
    assert.equal(input.size, 0);
    for (const [i, v] of values.entries()) {
        const row = table.get(i + 1);
        assert.equal(row.small, [127, 128, 16383, 16384, -32768, 32767][i % 6]);
        assert.equal(row.num, v >= -(2**31) && v < 2**31 ? v : -1);
        assert.equal(row.wide, v);
        assert.equal(row.flag, true);
        assert.equal(row.octet, 255);
        assert.equal(row.ratio, -1.25);
        assert.equal(row.cost, 3.125);
        assert.equal(row.title, i ? 'Aé中文🌙'.repeat(20) : '');
        assert.deepEqual(row.items, [1, 128, -2]);
    }
    for (const bad of [[2, 65], [1, 0x80], [2, 0xc2, 0], [3, 0xed, 0xa0, 0x80],
                       [4, 0xf4, 0x90, 0x80, 0x80], [3, 0xe0, 0x80, 0x80]]) {
        assert.throws(() => new ByteBuf(new Uint8Array(bad)).readString(), RangeError);
    }
    assert.throws(() => new ByteBuf(new Uint8Array([0xf0])).readInt(), RangeError);
    let reads = 0, fail = false;
    const read = file => {
        ++reads;
        if (fail && file === 'tbitem') throw Error('missing');
        const bytes = fs.readFileSync(lang + '/data/' + file + '.bin');
        return new Uint8Array(bytes).buffer;
    };
    const eager = new Tables(read);
    if (lang === 'ts') {
        assert.throws(() => eager.TbItem.getDataList().pop(), TypeError);
        assert.throws(() => eager.TbItem.getDataMap().clear(), TypeError);
    }
    assert.equal(reads, 5);
    assert.equal(eager.TbItem.get(eager.TbShop.get(eager.TbOrder.get(1).shop).item).price, 21);
    reads = 0;
    const t = new Tables(read, true);
    assert.equal(reads, 0);
    const first = t.TbOrder;
    assert.equal(t.load('TbOrder'), first);
    assert.equal(reads, 1);
    assert(!t.isLoaded('TbShop') && !t.isLoaded('TbItem'));
    assert.equal(t.TbItem.get(t.TbShop.get(first.get(1).shop).item).price, 21);
    assert.equal(reads, 3);
    assert.equal(t.TbAlpha.get(1).beta, 1);
    assert.equal(t.TbBeta.get(1).alpha, 1);
    assert.equal(reads, 5);
    assert(t.unload('TbItem') && !t.isLoaded('TbItem') && t.isLoaded('TbOrder') && t.isLoaded('TbAlpha'));
    fail = true;
    assert.throws(() => t.load('TbItem'), /missing/);
    assert(!t.isLoaded('TbItem') && t.isLoaded('TbShop') && t.isLoaded('TbAlpha'));
    fail = false;
    assert.equal(t.TbItem.get(1).price, 21);
    assert(t.unload('TbAlpha') && !t.isLoaded('TbAlpha') && t.isLoaded('TbBeta'));
    t.unloadAll();
    assert(!t.isLoaded('TbItem'));
    reads = 0;
    t.loadAll();
    t.loadAll();
    assert.equal(reads, 5);
    let calls = 0, broken = true;
    const readAsync = async file => {
        ++calls;
        if (broken && file === 'tbitem') throw new Error('offline');
        return fs.readFileSync(lang + '/data/' + file + '.bin');
    };
    const a = Tables.createAsync(readAsync);
    await assert.rejects(a.loadAsync('TbItem'), /offline/);
    assert(!a.isLoaded('TbItem'));
    broken = false;
    calls = 0;
    const [order, shop, item] = await Promise.all([a.loadAsync('TbOrder'), a.loadAsync('TbShop'), a.loadAsync('TbItem')]);
    assert.equal(calls, 3);
    assert.equal(item.get(shop.get(order.get(1).shop).item).price, 21);
    await a.loadManyAsync(['TbAlpha', 'TbBeta']);
    assert.equal(a.TbAlpha.get(1).beta, 1);
    assert.notEqual(await a.reloadAsync('TbOrder'), order);
    a.unloadMany(['TbItem', 'TbAlpha']);
    assert(!a.isLoaded('TbItem') && !a.isLoaded('TbAlpha') && a.isLoaded('TbOrder') && a.isLoaded('TbBeta'));
    const pending = a.loadAsync('TbItem');
    a.unload('TbItem');
    await assert.rejects(pending, /cancelled/);
    assert(!a.isLoaded('TbItem'));
    console.log(lang + ' OK');
}
""")
    run("node", "test.mjs")
    return values


def godot(values):
    write("project.godot", "config_version=5\n")
    script = """
extends SceneTree
const Tables = preload("res://gd/gen/schema.gd").CfgTables
var reads := 0

func read(file):
    reads += 1
    return FileAccess.get_file_as_bytes("res://gd/data/%s.bin" % file)

func _initialize():
    var eager = Tables.new(read)
    assert(reads == 5 and eager.tbItem.get_item(1).price == 21)
    reads = 0
    var t = Tables.new(read, true)
    assert(reads == 0)
    var first = t.tbItem
    assert(first == t.load_table("TbItem") and reads == 1)
    assert(t.unload("TbItem") and not t.is_loaded("TbItem"))
    assert(t.tbItem != first and reads == 2)
    t.unload_all()
    t.load_all()
    assert(reads == 7)
    var probe = preload("res://gd/probe/schema.gd").CfgTables.new(func(f): return FileAccess.get_file_as_bytes("res://gd/probeData/%s.bin" % f))
    assert(probe.tbScore.get_item(1, 2).points == 200)
    var values = @VALUES@
    for i in values.size():
        var row = probe.tbProbe.get_item(i + 1)
        assert(row.small == [127, 128, 16383, 16384, -32768, 32767][i % 6])
        assert(row.wide == values[i])
        assert(row.num == (values[i] if values[i] >= -2147483648 and values[i] <= 2147483647 else -1))
        assert(row.flag and row.octet == 255 and row.ratio == -1.25 and row.cost == 3.125)
        assert(row.title == ("Aé中文🌙".repeat(20) if i else "") and row.items == [1,128,-2])
    var bytes = read("tbitem")
    var attempts = [bytes.slice(0, bytes.size()-1), bytes + PackedByteArray([0]), bytes]
    var retry = Tables.new(func(_f): return attempts.pop_front(), true)
    assert(retry.tbItem == null and not retry.is_loaded("TbItem"))
    assert(retry.tbItem == null and not retry.is_loaded("TbItem"))
    assert(retry.tbItem.get_item(1).price == 21)
    print("GDScript OK")
    quit()
""".replace("@VALUES@", json.dumps(values))
    write("test.gd", script)
    result = subprocess.run([os.environ.get("GODOT", "godot"), "--headless", "--quit-after", "2", "--script", "test.gd"],
                            cwd=root, timeout=20, capture_output=True, check=True)
    assert b"GDScript OK" in result.stdout and b"SCRIPT ERROR" not in result.stderr, result.stderr
    print("GDScript OK")


with tempfile.TemporaryDirectory(prefix="luban-lazy-") as folder:
    root = Path(folder)
    generate()
    check_defaults()
    check_agent()
    check_data_formats()
    check_diagnostics()
    check_positions()
    csharp()
    values = scripts()
    if os.environ.get("GODOT") or shutil.which("godot"):
        godot(values)
    else:
        print("GDScript skipped (godot not found)")
