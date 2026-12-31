"""Compile and run callers against namespaced tables, vectors, indexes, references and collections."""
from pathlib import Path
import os
import shutil
import subprocess
import sys
import tempfile

repo = Path(__file__).resolve().parents[2]
exe = Path(sys.argv[1]).resolve(strict=True)


def write(name, body):
    dest = root / name
    dest.parent.mkdir(parents=True, exist_ok=True)
    dest.write_text(body, encoding="utf8")


def run(*args):
    subprocess.run(args, cwd=root, check=True, timeout=120)


def setup():
    write("Data/battle/Target.csv", "##var,id,tag\n##type,int,string\n,1,Hi\n,2,Hey\n")
    write("Data/Word.csv", "##var,key,val\n##type,string,string\n,k1,hello\n")
    write("Data/Scalar.csv", """##var,id,quality,bonus,starts,opt_target,opt_word,pos,offset,opt_pos,path
##type,int,string#set=COMMON|RARE,int?,datetime,int?#ref=battle.Target,string?#ref=Word,vec2,vec3,vec2?,list<vec2>
,1,RARE,null,2026-01-01 00:00:00,null,null,1.5;2.5,1;-2.5;3,,0;0|3;4
,2,COMMON,-128,2026-01-02,2,k1,5:6,0:0:0,7.5:8.5,
""")
    write("Data/Other.csv", """##var,id,items,set_items,by_name
##type,int,list<int#ref=battle.TbTarget>,set<int#ref=battle.TbTarget>,map<string:int#ref=battle.TbTarget>
,1,1|2,1|2,hi=1|hey=2
""")
    write("Data/Nested.csv", """##var,id,grid,groups,pairs
##type,int,list<list<int>#sep=:>,map<string:list<int>#sep=;>,list<map<string:int>#sep=;>
,1,1:2|3:4,a=1;2|b=3;4,a=1|b=2
""")
    write("Data/Global.csv", "##global,##type,##,\ntarget,int#ref=battle.TbTarget,目标,1\norigin,vec3,原点,1:2:3\n")
    write("Data/Zone.csv", "##list#index=id|code,id,code\n##type,int,string\n,1,east\n")
    write("Data/Rank.csv", "##list#index=id|stage+stars,id,stage,stars\n##type,int,int,int\n,9,2,3\n")
    write("Data/Score.csv", "##list#index=uid+stage,uid,stage,points\n##type,int,int,int\n,1,2,99\n")
    run(exe, "-c", "cs", "ts", "js", "gd", "--fieldNaming", "language")
    run(exe, "-c", "cs", "--codeOnly", "--fieldNaming", "language", "-x", "cs.vector=unity", "cs.outputFile=UnitySchema.cs", "outputCodeDir=Gen/unity/cs")


def cs():
    assert list((root / "Gen/all/cs").iterdir()) == [root / "Gen/all/cs/Schema.cs"]
    assert list((root / "Gen/unity/cs").iterdir()) == [root / "Gen/unity/cs/UnitySchema.cs"]
    write("Check.csproj", """<Project Sdk="Microsoft.NET.Sdk">
<PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net10.0</TargetFramework>
<EnableDefaultCompileItems>false</EnableDefaultCompileItems></PropertyGroup>
<ItemGroup><Compile Include="Program.cs;Gen/all/cs/Schema.cs"/></ItemGroup></Project>""")
    write("Program.cs", """using System;
using System.IO;
using System.Numerics;
var tables = new cfg.Tables(f => File.ReadAllBytes($"Gen/all/bin/{f}.bin"), true);
var row = tables.TbOther[1];
var s1 = tables.TbScalar[1];
var s2 = tables.TbScalar[2];
if (s1.Quality != "RARE" || s1.OptTarget != null || s1.OptWord != null)
    throw new Exception("nullable field mismatch on null");
if (tables.TbTarget.Get(s2.OptTarget.Value).Tag != "Hey" || tables.TbWord.Get(s2.OptWord).Val != "hello")
    throw new Exception("nullable key lookup mismatch on non-null");
if (s1.Pos != new Vector2(1.5f, 2.5f) || s1.Offset != new Vector3(1f, -2.5f, 3f) ||
    s1.OptPos != null || s1.Path.Count != 2 || s1.Path[1] != new Vector2(3f, 4f) ||
    s2.OptPos != new Vector2(7.5f, 8.5f) || tables.TbGlobal.Origin != new Vector3(1f, 2f, 3f))
    throw new Exception("dotnet vector mismatch");
var nested = tables.TbNested[1];
if (nested.Grid[1][1] != 4 || nested.Groups["b"][0] != 3 || nested.Pairs[0]["a"] != 1)
    throw new Exception("nested container mismatch");
cfg.battle.TTarget target = tables.TbTarget.Get(2);
if (row.Items[1] != 2 || !row.SetItems.Contains(2) || row.ByName["hey"] != 2 || target.Tag != "Hey" ||
    tables.TbRank.GetByStageStars(2, 3).Id != 9 || tables.TbZone.GetByCode("east").Id != 1 || tables.TbScore.Get(1, 2).Points != 99 ||
    tables.TbTarget.Get(tables.TbGlobal.Target).Tag != "Hi")
    throw new Exception("consumer API mismatch");
if (!tables.Unload("TbTarget") || !tables.IsLoaded("TbOther")) throw new Exception("unexpected cascade unload");
""")
    run("dotnet", "run", "--project", "Check.csproj")

    # Verify -x cs.vector=unity compiles without AllowUnsafeBlocks and reads the exact same binary payload.
    write("UnityStub.cs", """namespace UnityEngine
{
    public struct Vector2
    {
        public float x, y;
        public Vector2(float x, float y) { this.x = x; this.y = y; }
    }
    public struct Vector3
    {
        public float x, y, z;
        public Vector3(float x, float y, float z) { this.x = x; this.y = y; this.z = z; }
    }
}
""")
    write("CheckUnity.csproj", """<Project Sdk="Microsoft.NET.Sdk">
<PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net10.0</TargetFramework>
<EnableDefaultCompileItems>false</EnableDefaultCompileItems></PropertyGroup>
<ItemGroup><Compile Include="UnityStub.cs;ProgramUnity.cs;Gen/unity/cs/UnitySchema.cs"/></ItemGroup></Project>""")
    write("ProgramUnity.cs", """using System;
using System.IO;
var tables = new cfg.Tables(f => File.ReadAllBytes($"Gen/all/bin/{f}.bin"));
var s1 = tables.TbScalar[1];
var s2 = tables.TbScalar[2];
UnityEngine.Vector2 p = s1.Pos;
UnityEngine.Vector3 o = s1.Offset;
if (p.x != 1.5f || p.y != 2.5f || o.x != 1f || o.y != -2.5f || o.z != 3f ||
    s1.OptPos != null || s2.OptPos.Value.x != 7.5f || s2.OptPos.Value.y != 8.5f ||
    tables.TbGlobal.Origin.z != 3f)
    throw new Exception("unity vector mismatch");
Console.WriteLine("C# Unity OK");
""")
    run("dotnet", "run", "--project", "CheckUnity.csproj")


def scripts():
    write("Gen/all/js/package.json", '{"type":"module"}')
    write("Gen/all/ts/check.ts", """
import { Tables, Vector2, Vector3, battle } from "./schema"
export function api(t: Tables) {
    const target: battle.TTarget | undefined = t.TbTarget.get(t.TbGlobal.target)
    const origin: Vector3 = t.TbGlobal.origin
    const pos: Vector2 = t.TbScalar.get(1)!.pos
    const quality: "COMMON" | "RARE" = t.TbScalar.get(1)!.quality
    const ids: Set<number> = t.TbOther.get(1)!.setItems
    return [target, origin, pos, quality, ids, t.TbZone.getByCode("east"), t.TbScore.get(1, 2), t.TbRank.getByStageStars(2, 3)]
}
""")
    run(shutil.which("tsc.cmd") or "tsc", "--strict", "--target", "ES2017", "--lib", "ES2017",
        "--module", "commonjs", "Gen/all/ts/check.ts")
    write("check.mjs", """
import assert from "node:assert/strict";
import fs from "node:fs";
for (const lang of ["js","ts"]) {
    const api = await import("./Gen/all/"+lang+"/schema.js");
    const tables = new api.Tables(f => fs.readFileSync("Gen/all/bin/"+f+".bin"));
    assert(tables.TbTarget.get(tables.TbGlobal.target) instanceof (lang === "js" ? api.BattleTTarget : api.battle.TTarget));
    assert.deepEqual(tables.TbGlobal.origin, { x: 1, y: 2, z: 3 });
    const s1 = tables.TbScalar.get(1);
    const s2 = tables.TbScalar.get(2);
    assert.equal(s1.quality, "RARE");
    assert.equal(s1.optTarget, undefined);
    assert.equal(s1.optWord, undefined);
    assert.deepEqual(s1.pos, { x: 1.5, y: 2.5 });
    assert.deepEqual(s1.offset, { x: 1, y: -2.5, z: 3 });
    assert.equal(s1.optPos, undefined);
    assert.deepEqual(s1.path, [{ x: 0, y: 0 }, { x: 3, y: 4 }]);
    assert.deepEqual(s2.optPos, { x: 7.5, y: 8.5 });
    assert.equal(tables.TbTarget.get(s2.optTarget).tag, "Hey");
    assert.equal(tables.TbWord.get(s2.optWord).val, "hello");
    const nested = tables.TbNested.get(1);
    assert.deepEqual(nested.grid, [[1,2],[3,4]]);
    assert.deepEqual(nested.groups.get("b"), [3,4]);
    assert.equal(nested.pairs[0].get("a"), 1);
    assert.equal(tables.TbTarget.get(tables.TbGlobal.target).tag, "Hi");
    assert(tables.TbOther.get(1).setItems.has(2));
    assert.equal(tables.TbOther.get(1).byName.get("hey"), 2);
    assert.equal(tables.TbZone.getByCode("east").id, 1);
    assert.equal(tables.TbRank.getByStageStars(2, 3).id, 9);
    assert.equal(tables.TbScore.get(1, 2).points, 99);
}
""")
    run("node", "check.mjs")


def godot():
    write("project.godot", 'config_version=5\n[application]\nconfig/name="Luban"\n')
    script = """extends SceneTree
const SchemaFile = preload("res://Gen/all/gd/schema.gd")
func read(name):
    return SchemaFile.ByteBuf.new(FileAccess.get_file_as_bytes("res://Gen/all/bin/%s.bin" % name))
func _initialize():
    var tables = SchemaFile.CfgTables.new(read)
    assert(tables.tbTarget.get_item(1) is SchemaFile.BattleTTarget)
    assert(tables.tbZone.get_item_by_code("east").id == 1)
    assert(tables.tbZone.get_id_data_map()[1].code == "east")
    assert(tables.tbRank.get_item_by_stage_stars(2, 3).id == 9)
    assert(tables.tbScore.get_item(1, 2).points == 99)
    var first = tables.tbScalar.get_item(1)
    var second = tables.tbScalar.get_item(2)
    assert(first.quality == "RARE" and first.starts == 1767196800)
    assert(first.bonus == null and second.bonus == -128)
    assert(first.pos == Vector2(1.5, 2.5) and first.offset == Vector3(1.0, -2.5, 3.0))
    assert(first.opt_pos == null and second.opt_pos == Vector2(7.5, 8.5))
    assert(first.path == [Vector2(0, 0), Vector2(3, 4)])
    assert(tables.tbGlobal.target == 1 and tables.tbGlobal.origin == Vector3(1.0, 2.0, 3.0))
    var other = tables.tbOther.get_item(1)
    assert(other.set_items == [1,2] and other.items == [1,2] and other.by_name["hey"] == 2)
    var nested = tables.tbNested.get_item(1)
    assert(nested.grid[1][1] == 4 and nested.groups["b"][0] == 3 and nested.pairs[0]["a"] == 1)
    print("Consumer OK")
    quit()
"""
    write("check.gd", script)
    result = subprocess.run([os.environ.get("GODOT", "godot"), "--headless", "--quit-after", "2", "--script", "check.gd"],
                            cwd=root, capture_output=True, timeout=20)
    assert result.returncode == 0 and b"Consumer OK" in result.stdout and b"ERROR" not in result.stderr, result.stderr


with tempfile.TemporaryDirectory(prefix="luban-api-") as folder:
    root = Path(folder)
    setup()
    cs()
    scripts()
    if os.environ.get("GODOT") or shutil.which("godot"):
        godot()
    else:
        print("GDScript skipped (godot not found)")
    print("Generated API OK")
