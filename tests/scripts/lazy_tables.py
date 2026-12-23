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
    write("Data/#Item.csv", "##var#output=goods,id,price\n##type,int,int\n,1,21\n")
    write("Data/#Shop.csv", "##var,id,item\n##type,int,int#ref=TbItem\n,1,1\n")
    write("Data/#Alpha.csv", "##var,id,beta\n##type,int,int#ref=TbBeta\n,1,1\n")
    write("Data/#Beta.csv", "##var,id,alpha\n##type,int,int#ref=TbAlpha\n,1,1\n")
    write("Data/#Order.csv", "##var,id,shop\n##type,int,int#ref=TbShop\n,1,1\n")
    base = [exe, "--dataDir", "Data", "-t", "all"]
    run(*base, "-c", "schema-json", "-x", "outputCodeDir=schema")
    schema = json.loads((root / "schema/schema.json").read_text(encoding="utf-8-sig"))
    assert "TbItem" in json.dumps(schema)
    run(*base, "-f", "--strict", "--errorFormat", "json")
    for lang in ["cs-bin", "typescript-bin", "javascript-bin", "gdscript-json"]:
        data = "json" if lang == "gdscript-json" else "bin"
        run(*base, "-c", lang, "-d", data, "-x", f"outputCodeDir={lang}/gen",
            "-x", f"outputDataDir={lang}/data")


def check_data_formats():
    base = [exe, "--dataDir", "Data", "-t", "all"]
    default_bin = (root / "cs-bin/data/goods.bin").read_bytes()
    compact = (root / "gdscript-json/data/goods.json").read_text(encoding="utf-8-sig")
    assert compact == '[{"id":1,"price":21}]', compact
    for suffix in ("bytes", ".bytes", "dat"):
        run(*base, "-d", "bin", "-x", f"bin.fileExt={suffix}", "-x", "outputDataDir=custom")
        output = root / "custom" / ("goods." + suffix.lstrip("."))
        assert output.read_bytes() == default_bin
    run(*base, "-d", "json", "-x", "json.compact=false", "-x", "outputDataDir=pretty")
    pretty = (root / "pretty/goods.json").read_text(encoding="utf-8-sig")
    assert "\n" in pretty and json.loads(pretty) == json.loads(compact)
    for target in ("bin-offset", "json2", "json-convert"):
        result = subprocess.run([*base, "-d", target, "-x", "outputDataDir=removed",
                                 "--errorFormat", "json"], cwd=root, capture_output=True)
        assert result.returncode == 1 and target in result.stderr.decode("utf-8"), result


def check_diagnostics():
    write("Invalid/#Invalid.csv", '##var,id,price\n##type,int,"int#range=[1,99]"\n,1,100\n')
    result = subprocess.run([exe, "--dataDir", "Invalid", "-t", "all", "-f", "--strict",
                             "--errorFormat", "json"], cwd=root, capture_output=True)
    assert result.returncode == 1, result
    report = json.loads(result.stderr)
    assert report["ok"] is False and report["errors"][0]["category"] == "validation", report


def csharp():
    for source in (repo / "src/Luban.Tests/RuntimeSupport").glob("*.cs"):
        shutil.copy(source, root / "cs-bin")
    write("cs-bin/Test.csproj", """<Project Sdk="Microsoft.NET.Sdk">
<PropertyGroup>
  <TargetFramework>net10.0</TargetFramework>
  <OutputType>Exe</OutputType>
  <AllowUnsafeBlocks>true</AllowUnsafeBlocks>
</PropertyGroup>
</Project>""")
    write("cs-bin/Program.cs", """
using System;
using System.IO;
using cfg;

void Check(bool ok) { if (!ok) throw new Exception("Failed table cache check"); }
int reads = 0;
bool fail = false;
Luban.ByteBuf Read(string file) {
    reads++;
    if (fail && file == "goods") throw new IOException();
    return new Luban.ByteBuf(File.ReadAllBytes($"cs-bin/data/{file}.bin"));
}
var eager = new Tables(Read);
Check(reads == 5 && eager.TbOrder[1].Shop_Ref.Item_Ref.Price == 21);
reads = 0;
var t = new Tables(Read, lazy: true);
Check(reads == 0 && !t.IsLoaded("TbOrder"));
var first = t.TbOrder;
Check(first == t.Load("TbOrder") && first[1].Shop_Ref.Item_Ref == t.TbItem[1] && reads == 3);
Check(t.TbAlpha[1].Beta_Ref.Alpha_Ref == t.TbAlpha[1] && reads == 5);
Check(t.Unload("TbItem") && !t.IsLoaded("TbOrder") && t.IsLoaded("TbAlpha"));
Check(!t.Unload("TbItem"));
fail = true;
try { t.Load("TbOrder"); throw new Exception(); } catch (IOException) { }
Check(!t.IsLoaded("TbOrder") && !t.IsLoaded("TbShop") && t.IsLoaded("TbAlpha"));
fail = false;
Check(t.TbOrder[1].Shop_Ref.Item_Ref != first[1].Shop_Ref.Item_Ref);
Check(t.Unload("TbBeta") && !t.IsLoaded("TbAlpha"));
t.UnloadAll();
Check(!t.IsLoaded("TbShop"));
reads = 0;
t.LoadAll();
t.LoadAll();
Check(reads == 5);
Console.WriteLine("C# OK");
""")
    run("dotnet", "run", "--project", "cs-bin/Test.csproj")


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
    write("Reader/#Score.csv", "##var#mode=list#index=uid+stage,uid,stage,points\n"
                               "##type,int,int,int\n,1,2,200\n")
    base = [exe, "--dataDir", "Reader", "-t", "all"]
    run(*base, "-f", "--strict", "--errorFormat", "json")
    for lang in ("typescript", "javascript"):
        run(*base, "-c", lang + "-bin", "-d", "bin", "-x", f"outputCodeDir={lang}-bin/probe",
            "-x", f"outputDataDir={lang}-bin/probeData")
    write("typescript-bin/readonly.ts", """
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
        "--module", "commonjs", "typescript-bin/readonly.ts", "typescript-bin/probe/schema.ts")
    write("javascript-bin/package.json", '{"type":"module"}')
    write("test.mjs", """
import assert from 'node:assert/strict';
import fs from 'node:fs';
globalThis.TextDecoder = globalThis.TextEncoder = globalThis.Buffer = undefined;
for (const lang of ['javascript', 'typescript']) {
    const {Tables, ByteBuf} = await import('./' + lang + '-bin/gen/schema.js');
    const probe = await import('./' + lang + '-bin/probe/schema.js');
    const values = """ + str(values) + """;
    const raw = fs.readFileSync(lang + '-bin/probeData/tbprobe.bin');
    const storage = new Uint8Array(raw.length + 10);
    storage.set(raw, 3);
    const input = new probe.ByteBuf(storage.subarray(3, 3 + raw.length));
    const tables = new probe.Tables(file => file === 'tbprobe'
        ? input : new probe.ByteBuf(fs.readFileSync(lang + '-bin/probeData/' + file + '.bin')));
    const table = tables.TbProbe;
    if (lang === 'typescript') {
        assert.equal(tables.TbScore.get(1, 2).points, 200);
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
        if (fail && file === 'goods') throw Error('missing');
        const bytes = fs.readFileSync(lang + '-bin/data/' + file + '.bin');
        return new ByteBuf(new Uint8Array(bytes).buffer);
    };
    const eager = new Tables(read);
    if (lang === 'typescript') {
        assert.throws(() => eager.TbItem.getDataList().pop(), TypeError);
        assert.throws(() => eager.TbItem.getDataMap().clear(), TypeError);
    }
    assert.equal(reads, 5);
    assert.equal(eager.TbOrder.get(1).shop_ref.item_ref.price, 21);
    reads = 0;
    const t = new Tables(read, true);
    assert.equal(reads, 0);
    const first = t.TbOrder;
    assert.equal(t.load('TbOrder'), first);
    assert.equal(first.get(1).shop_ref.item_ref, t.TbItem.get(1));
    assert.equal(reads, 3);
    assert.equal(t.TbAlpha.get(1).beta_ref.alpha_ref, t.TbAlpha.get(1));
    assert.equal(reads, 5);
    assert(t.unload('TbItem') && !t.isLoaded('TbOrder') && t.isLoaded('TbAlpha'));
    fail = true;
    assert.throws(() => t.load('TbOrder'), /missing/);
    assert(!t.isLoaded('TbOrder') && !t.isLoaded('TbShop') && t.isLoaded('TbAlpha'));
    fail = false;
    assert.notEqual(t.TbOrder.get(1).shop_ref.item_ref, first.get(1).shop_ref.item_ref);
    assert(t.unload('TbAlpha') && !t.isLoaded('TbBeta'));
    t.unloadAll();
    assert(!t.isLoaded('TbItem'));
    reads = 0;
    t.loadAll();
    t.loadAll();
    assert.equal(reads, 5);
    console.log(lang + ' OK');
}
""")
    run("node", "test.mjs")


def godot():
    write("project.godot", "config_version=5\n")
    write("test.gd", """
extends SceneTree
const Tables = preload("res://gdscript-json/gen/schema.gd").CfgTables
var reads := 0

func read(file):
    reads += 1
    return JSON.parse_string(FileAccess.get_file_as_string("res://gdscript-json/data/%s.json" % file))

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
    print("GDScript OK")
    quit()
""")
    result = subprocess.run([os.environ.get("GODOT", "godot"), "--headless", "--script", "test.gd"],
                            cwd=root, timeout=20, stdout=subprocess.PIPE, check=True)
    assert b"GDScript OK" in result.stdout
    print("GDScript OK")


with tempfile.TemporaryDirectory(prefix="luban-lazy-") as folder:
    root = Path(folder)
    generate()
    check_data_formats()
    check_diagnostics()
    csharp()
    scripts()
    godot()
