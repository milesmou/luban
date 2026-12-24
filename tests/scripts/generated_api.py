"""Compile and run callers against namespaced tables, indexes, references and collections."""
from pathlib import Path
import os
import shutil
import subprocess
import sys
import tempfile

repo = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(repo / "go"))
from compat import inheritance_files

exe = Path(sys.argv[1]).resolve(strict=True)


def write(name, body):
    dest = root / name
    dest.parent.mkdir(parents=True, exist_ok=True)
    dest.write_text(body, encoding="utf8")


def run(*args):
    subprocess.run(args, cwd=root, check=True, timeout=120)


def setup():
    write("Data/battle/#Target.csv", "##var,id,tag\n##type,int,string\n,1,Hi\n,2,Hey\n")
    inheritance_files(root / "Data")
    write("Data/#Other.csv", """##var,id,items,array_items,set_items,by_name
##type,int,"(list#sep=|),int#ref=battle.TbTarget","(array#sep=|),int#ref=battle.TbTarget","(set#sep=|),int#ref=battle.TbTarget","(map#sep=|),string,int#ref=battle.TbTarget"
,1,1|2,1|2,1|2,hi|1|hey|2
""")
    write("Data/#Nested.csv", """##var,id,grid,groups,pairs
##type,int,"(list#sep=|),(list#sep=:),int","(map#sep=|),string,(list#sep=:),int","(list#sep=|),(map#sep=:),string,int"
,1,1:2|3:4,a|1:2|b|3:4,a:1|b:2
""")
    write("Data/#Global.csv", "##var#mode=one,target\n##type,int#ref=battle.TbTarget\n,1\n")
    write("Data/#Zone.csv", '"##var#mode=list#index=id,code",id,code\n##type,int,string\n,1,east\n')
    run(exe, "-c", "cs-bin", "cs-dotnet-json", "typescript-bin",
        "typescript-json", "javascript-bin", "javascript-json", "gdscript-json", "schema-json")


def cs():
    for source in (repo / "tests/runtime/csharp").glob("*.cs"):
        shutil.copy(source, root / source.name)
    for target, loader in [
        ("cs-bin", 'new Luban.ByteBuf(File.ReadAllBytes($"Gen/all/bin/{f}.bin"))'),
        ("cs-dotnet-json", 'JsonDocument.Parse(File.ReadAllBytes($"Gen/all/json/{f}.json")).RootElement')
    ]:
        write("Check.csproj", f"""<Project Sdk="Microsoft.NET.Sdk">
<PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net10.0</TargetFramework>
<AllowUnsafeBlocks>true</AllowUnsafeBlocks><EnableDefaultCompileItems>false</EnableDefaultCompileItems></PropertyGroup>
<ItemGroup><Compile Include="*.cs;Gen/all/{target}/**/*.cs"/></ItemGroup></Project>""")
        write("Program.cs", """using System;
using System.IO;
using System.Text.Json;
var tables = new cfg.Tables(f => LOADER, true);
var row = tables.TbOther[1];
var buff = tables.TbBuff[1];
if (buff.Effect is not cfg.Pulse { Duration: 2, Hp: 5, Period: 8 } ||
    buff.Healing is not cfg.Pulse { Period: 3 } || buff.Effects[1] is not cfg.Boost { Speed: 4 })
    throw new Exception("polymorphic dispatch mismatch");
var nested = tables.TbNested[1];
if (nested.Grid[1][1] != 4 || nested.Groups["b"][0] != 3 || nested.Pairs[0]["a"] != 1)
    throw new Exception("nested container mismatch");
cfg.battle.Target target = tables.TbTarget.Get(2);
if (row.Items_Ref[1] != target || row.ArrayItems_Ref[1] != target ||
    !row.SetItems_Ref.Contains(target) || row.ByName_Ref["hey"] != target ||
    tables.TbZone.GetByCode("east").Id != 1 || tables.TbGlobal.Data.Target_Ref.Tag != "Hi")
    throw new Exception("consumer API mismatch");
if (!tables.Unload("TbTarget") || tables.IsLoaded("TbOther")) throw new Exception("stale reference");
""".replace("LOADER", loader))
        run("dotnet", "run", "--project", "Check.csproj")


def scripts():
    for fmt in ("bin", "json"):
        write(f"Gen/all/javascript-{fmt}/package.json", '{"type":"module"}')
        write(f"Gen/all/typescript-{fmt}/check.ts", """
import { Tables, battle } from "./schema"
export function api(t: Tables) {
    const target: battle.Target | undefined = t.TbGlobal.target_ref
    const ids: Set<number> = t.TbOther.get(1)!.setItems
    return [target, ids, t.TbZone.getByCode("east")]
}
""")
    run(shutil.which("tsc.cmd") or "tsc", "--strict", "--target", "ES2017", "--lib", "ES2017",
        "--module", "commonjs", *[f"Gen/all/typescript-{fmt}/check.ts" for fmt in ("bin", "json")])
    write("check.mjs", """
import assert from "node:assert/strict";
import fs from "node:fs";
for (const lang of ["javascript","typescript"]) for (const fmt of ["bin","json"]) {
    const api = await import("./Gen/all/"+lang+"-"+fmt+"/schema.js");
    const tables = new api.Tables(f => {
        const data = fs.readFileSync("Gen/all/"+fmt+"/"+f+"."+fmt);
        return fmt === "bin" ? new api.ByteBuf(data) : JSON.parse(data);
    });
    assert(tables.TbGlobal.target_ref instanceof (lang === "javascript" ? api.BattleTarget : api.battle.Target));
    const buff = tables.TbBuff.get(1);
    assert(buff.effect instanceof api.Pulse && buff.effect instanceof api.Heal);
    assert.deepEqual([buff.effect.duration, buff.effect.hp, buff.effect.period], [2,5,8]);
    assert.equal(buff.healing.period, 3);
    assert.equal(buff.effects[1].speed, 4);
    const nested = tables.TbNested.get(1);
    assert.deepEqual(nested.grid, [[1,2],[3,4]]);
    assert.deepEqual(nested.groups.get("b"), [3,4]);
    assert.equal(nested.pairs[0].get("a"), 1);
    assert.equal(tables.TbGlobal.target_ref.tag, "Hi");
    // The original JSON loader preserves the array, even though its TS declaration says Set.
    if (fmt === "bin") assert(tables.TbOther.get(1).setItems.has(2));
    else assert.deepEqual(tables.TbOther.get(1).setItems, [1, 2]);
    assert.equal(tables.TbOther.get(1).byName.get("hey"), 2);
    if (lang === "typescript") assert.equal(tables.TbZone.getByCode("east").id, 1);
}
""")
    run("node", "check.mjs")


def godot():
    write("project.godot", 'config_version=5\n[application]\nconfig/name="Luban"\n')
    write("check.gd", """extends SceneTree
const SchemaFile = preload("res://Gen/all/gdscript-json/schema.gd")
func read(name):
    return JSON.parse_string(FileAccess.get_file_as_string("res://Gen/all/json/%s.json" % name))
func _initialize():
    var tables = SchemaFile.CfgTables.new(read)
    assert(tables.tbTarget.get_item(1) is SchemaFile.BattleTarget)
    assert(tables.tbZone.get_item_by_code("east").id == 1)
    assert(tables.tbZone.get_id_data_map()[1].code == "east")
    var buff = tables.tbBuff.get_item(1)
    assert(buff.effect is SchemaFile.Pulse and buff.effect.hp == 5 and buff.effect.period == 8)
    assert(buff.healing.period == 3 and buff.effects[1].speed == 4)
    var nested = tables.tbNested.get_item(1)
    assert(nested.grid[1][1] == 4 and nested.groups["b"][0] == 3 and nested.pairs[0]["a"] == 1)
    print("Consumer OK")
    quit()
""")
    result = subprocess.run([os.environ.get("GODOT", "godot"), "--headless", "--script", "check.gd"],
                            cwd=root, capture_output=True, timeout=20)
    assert result.returncode == 0 and b"Consumer OK" in result.stdout, result.stderr


with tempfile.TemporaryDirectory(prefix="luban-api-") as folder:
    root = Path(folder)
    setup()
    cs()
    scripts()
    godot()
    print("Generated API OK")
