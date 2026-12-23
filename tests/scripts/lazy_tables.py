"""Run with Python 3, .NET 10, Node, tsc and Godot 4 against a published Luban."""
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
    run(*base, "-f", "--strict", "--errorFormat", "json")
    for lang in ["cs-bin", "typescript-bin", "javascript-bin", "gdscript-json"]:
        data = "json" if lang == "gdscript-json" else "bin"
        run(*base, "-c", lang, "-d", data, "-x", f"outputCodeDir={lang}/gen",
            "-x", f"outputDataDir={lang}/data")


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
    return new Luban.ByteBuf(File.ReadAllBytes($"cs-bin/data/{file}.bytes"));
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
    # Each integer in this fixture fits in a single Luban byte.
    write("typescript-bin/luban/ByteBuf.ts", """
export default class ByteBuf {
    private i = 0
    constructor(private data: Uint8Array) {}
    readInt() { return this.data[this.i++] }
}
""")
    run(shutil.which("tsc.cmd") or "tsc", "--strict", "--target", "ES2020", "--module",
        "commonjs", "typescript-bin/gen/schema.ts")
    write("javascript-bin/package.json", '{"type":"module"}')
    write("test.mjs", """
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { Tables as JS } from './javascript-bin/gen/schema.js';
import { Tables as TS } from './typescript-bin/gen/schema.js';
for (const [lang, Tables] of [['javascript', JS], ['typescript', TS]]) {
    let reads = 0, fail = false;
    const read = file => {
        ++reads;
        if (fail && file === 'goods') throw Error('missing');
        const bytes = fs.readFileSync(lang + '-bin/data/' + file + '.bytes');
        let i = 0;
        return { readInt: () => bytes[i++] };
    };
    const eager = new Tables(read);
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
    csharp()
    scripts()
    godot()
