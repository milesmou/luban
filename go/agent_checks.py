"""Black-box checks for Agent commands, data isolation and output safety."""
import json
import re
from pathlib import Path
import subprocess
import tempfile

from openpyxl import Workbook


def check_agent(exe):
    from regression import example_files
    with tempfile.TemporaryDirectory(prefix="luban-agent-") as folder:
        root = Path(folder)
        data = root / "Data"
        data.mkdir()
        example_files(data)
        calls = 0

        def call(*args, error=False):
            nonlocal calls
            calls += 1
            p = subprocess.run([exe, *args], cwd=root, capture_output=True, timeout=20)
            assert p.returncode == int(error), p
            if error:
                assert not p.stdout, p
                report = json.loads(p.stderr)
                assert report["errorCount"] == len(report["errors"]) > 0
                assert report["ok"] is False and report["exitCode"] == 1
                assert all("suggestion" not in e for e in report["errors"]), report
                return report
            assert not p.stderr, p
            return json.loads(p.stdout)

        def failure(*args):
            return call(*args, error=True)["errors"][0]

        def write(name, text):
            (data / (name + ".csv")).write_text(text, encoding="utf8")

        usage = subprocess.run([exe, "--help"], cwd=root, capture_output=True, check=True).stderr
        manual = (Path(__file__).resolve().parents[1] / "docs/Agent使用说明文档.md").read_bytes()
        for flag in re.findall(rb"^  (?:-\w, )?(--\w+)", usage, re.M):
            assert flag in manual, flag
        for flag in (b"--file", b"--ext", b"--unity", b"--noClean", b"format"):
            assert flag in usage and flag in manual, flag
        assert b"{{OPTIONS}}" not in usage and b"{{VERSION}}" not in usage
        # Validate the CSV examples shipped with the ZIP and npm package.
        examples = Path(__file__).resolve().parents[1] / "_examples"
        for name in ("Item.csv", "Shop.csv", "Spawn.csv"):
            payload = (examples / name).read_bytes()
            assert payload.startswith(b"\xef\xbb\xbf") and b"\r\n" in payload
            assert payload == (data / name).read_bytes()
        assert call("--checkExcel", "--dataDir", str(examples))["csvFiles"] == 3
        audit_dir = root / "Audit"
        audit_dir.mkdir()
        audit_file = audit_dir / "Test.csv"
        audit = ("--checkExcel", "--dataDir", str(audit_dir))
        assert call(*audit)["csvFiles"] == 0
        audit_file.write_text("##var,id,code\n##type,int,string\n,1,0012\n,2,1E10\n,3,1-2\n"
                              ",4,1234567890123456\n,5,1:2\n,6,=1+2\n,7,123\n,8,TRUE\n#,9,@formula\n", encoding="utf8")
        snapshot = audit_file.read_bytes()
        report = call(*audit, error=True)
        issues = {e["code"]: e for e in report["errors"]}
        assert set(issues) == {"error.excel." + cat for cat in
                              ("missing_bom", "leading_zero", "scientific", "date", "precision",
                               "time", "formula", "numeric_text", "boolean_text")}, report
        assert issues["error.excel.leading_zero"]["row"] == 3
        assert issues["error.excel.formula"]["column"] == 3
        assert audit_file.read_bytes() == snapshot and not (root / "Gen").exists()
        assert call("get", "Test", "1", "--dataDir", str(audit_dir)) == [{"id": 1, "code": "0012"}]
        for text, expected in [
            ("##var;id;name\n##type;int;string\n;1;name", "delimiter"),
            ("##var\tid\tx\n##type\tint\tstring", "delimiter"),
            ('##var,id\n##type,int\n,"unfinished', "invalid_csv"),
            ("##global,##type,\ncode,string,123\n", "numeric_text"),
        ]:
            audit_file.write_text(text, encoding="utf-8-sig")
            assert failure(*audit)["code"] == "error.excel." + expected
        audit_file.write_bytes(b"\xef\xbb\xbf##var,id\n##type,string\n,\xff\n")
        assert failure(*audit)["code"] == "error.excel.encoding"
        audit_file.write_text("##var,id\n##type,string\n" + ",001\n" * 51, encoding="utf-8-sig")
        report = call(*audit, error=True)
        assert report["errorCount"] == 1 and "truncated" not in report
        group = report["errors"][0]
        assert group["severity"] == "warning" and group["count"] == 51
        assert group["field"] == "id" and group["sampleRows"] == [3, 4, 5]
        audit_file.write_text("##var," + ",".join(f"f{i}" for i in range(51)) + "\n##type" +
                              ",string" * 51 + "\n" + ",001" * 51 + "\n,=1+2\n", encoding="utf-8-sig")
        report = call(*audit, error=True)
        assert report["errorCount"] == 50 and report["truncated"]
        assert report["errors"][0]["severity"] == "high" and report["errors"][0]["row"] == 4
        audit_file.write_text("##var,id,\n##type,int,string\n,1\n,2,x,y\n", encoding="utf-8-sig")
        assert {e["code"] for e in call(*audit, error=True)["errors"]} == {
            "error.excel.extra_column", "error.excel.short_row", "error.excel.missing_header"}
        audit_file.write_text("##var,id,pos,items\n##type,int,vec2,map<int:int>\n,-1,-3;2,1=2|3=4\n",
                              encoding="utf-8-sig", newline="\r\n")
        assert call(*audit)["csvFiles"] == 1
        assert call("get", "Test", "--dataDir", str(audit_dir))[0]["items"] == [[1, 2], [3, 4]]
        assert failure("--dryRun")["code"] == "error.cli.dry_run_without_target"
        for args in [("--checkExcel", "-c", "ts"), ("list", "--checkExcel"), ("--codeOnly",),
                     ("-c", "ts", "-d", "bin", "--codeOnly"), ("-c", "cs", "ts", "--codeDir", "out"),
                     ("-c", "ts", "--codeOnly", "--binDir", "out"), ("--out", "out"),
                     ("-c", "ts", "--codeDir", "out", "-x", "ts.outputCodeDir=another")]:
            assert failure(*args)["category"] == "cli"
        assert not (root / "Gen").exists()
        for alias, target in [("c", "client"), ("s", "server")]:
            assert call("get", "Item", "-t", alias) == call("get", "Item", "-t", target)
            assert call("-c", "ts", "-t", alias, "--dryRun") == call("-c", "ts", "-t", target, "--dryRun")
        assert "price" not in call("get", "Item", "-t", "c")[0]
        assert "icon" not in call("get", "Item", "-t", "s")[0]
        custom = ("--dataDir", str(audit_dir), "-c", "ts")
        assert call(*custom, "--codeOnly", "--codeDir", "Only")["created"] == 1
        assert (root / "Only/schema.ts").is_file() and not (root / "Gen").exists()
        assert call(*custom, "--codeDir", "Code", "--binDir", "Bytes")["created"] == 2
        assert (root / "Code/schema.ts").is_file() and (root / "Bytes/tbtest.bin").is_file()
        assert call(*custom, "cs", "--out", "Separate")["created"] == 3
        assert all((root / "Separate" / path).is_file() for path in ("ts/schema.ts", "cs/Schema.cs", "bin/tbtest.bin"))
        assert call(*custom, "-x", "outputCodeDir=Only", "--dryRun")["created"] == 1
        assert not (root / "Gen").exists()

        check_csv_and_outputs(root, call, failure)

        # Follow the standalone first-table walkthrough with the actual CSV
        # from the manual. Commands are fixed here, never executed from Markdown.
        sample = root / "Sample"
        (sample / "Data").mkdir(parents=True)
        (sample / "Data" / "Level.csv").write_bytes((data / "Level.csv").read_bytes())
        selected = ["--dataDir", "Sample/Data"]
        level = call("info", "Level", *selected)
        assert level["bean"] == "TLevel"
        assert level["name"] == "TbLevel" and level["key"] == "id" and level["fields"]["exp"] == "int"
        assert call("get", "Level", "2", *selected) == [{"id": 2, "exp": 250}]
        stats = call("-c", "cs", *selected, "-x", "outputCodeDir=Sample/Gen/all/cs",
                     "outputDataDir=Sample/Gen/all/bin")
        assert stats["tables"] == 1 and stats["records"] == 2
        assert list((sample / "Gen/all/cs").iterdir()) == [sample / "Gen/all/cs/Schema.cs"]
        assert (sample / "Gen/all/bin/tblevel.bin").is_file()
        call("-c", "cs", *selected, "-x", "outputCodeDir=Sample/Gen/custom/cs",
             "cs.outputFile=LevelSchema.cs", "outputDataDir=Sample/Gen/custom/bin")
        assert (sample / "Gen/custom/cs/LevelSchema.cs").is_file()
        preview = call("-t", "client", "-c", "ts", "--dryRun")
        paths = {Path(c["path"]).as_posix() for c in preview["changes"]}
        assert {"Gen/client/ts/schema.ts", "Gen/client/bin/tbitem.bin"} <= paths
        assert not (root / "Gen").exists()

        item, shop, spawn = call("info", "Item", "Shop", "Spawn")
        assert item == call("info", "Item")
        assert "beans" not in item and "enums" not in item
        assert shop["dependencies"] == ["TbItem"]
        assert spawn["fields"]["pos"] == "vec2" and spawn["fields"]["offset"] == "vec3"
        assert call("get", "Game") == [{"max_level": 80, "debug_mode": False}]
        assert call("get", "Spawn", "1") == [{
            "id": 1, "pos": {"x": 10.5, "y": 20}, "offset": {"x": 1, "y": -2.5, "z": 3},
            "waypoints": [{"x": 0, "y": 0}, {"x": 5, "y": 10}],
        }]
        assert [r["id"] for r in call("get", "Item", "1002", "9999", "1001")] == [1002, 1001]
        assert call("get", "Item", "--where", "quality=RARE") == call("get", "Item", "1002")
        assert call("get", "Item", "--where", "quality=RARE", "--where", "price=20") == []
        assert call("get", "Item", "--offset", "1", "--limit", "1")[0]["id"] == 1002
        assert call("get", "Item", "--limit", "0") == []
        assert call("get", "Item", "--offset", "200") == []
        assert call("get", "Item", "--where", "note=null")[0]["id"] == 1001
        failure("get", "Item", "--where", "price=20", "-t", "client")
        failure("get", "Spawn", "--where", "pos=10.5:20")
        failure("get", "Item", "--where", "x")
        failure("get", "Item", "--limit", "-1")
        failure("get", "Item", "--offset", "x")
        failure("info", "Item", "--limit", "1")
        failure("refs", "Item")
        assert call("deps", "Shop") == {k:shop[k] for k in ("name", "dependencies", "dependents")}
        assert call("deps", "Item", "Shop") == [call("deps", "Item"), call("deps", "Shop")]
        failure("deps")
        assert call("get", "Item", "--fields", "title,id", "--where", "quality=COMMON") == [{"title":"\u6728\u5251","id":1001}]
        assert call("get", "Item", "1002", "1001", "--fields", "id", "--offset", "1") == [{"id":1001}]
        assert call("get", "Item", "--count") == {"count":2}
        assert call("get", "Item", "--count", "--where", "quality=RARE") == {"count":1}
        assert call("get", "Item", "1002", "1002", "9999", "--count") == {"count":2}
        assert call("get", "Item", "--where", "id=0", "--count") == {"count":0}
        for arg in ("price", "unknown", "id,id", "id,"):
            assert failure("get", "Item", "-t", "client", "--fields", arg)["code"]=="error.cli.invalid_projection"
        for args in [("info", "Item", "--count"), ("list", "--fields", "id"),
                     ("get","Item","--count","--limit","1"), ("get","Item","--count","--fields","id")]:
            assert failure(*args)["category"]=="cli"
        failure("info", "Item", "Missing")
        assert failure("info", "Itme")["table"] == "Itme"
        write("Inventory", '##var,id,items,by_key\n##type,int,list<int#ref=TbItem>,map<string:int#ref=TbItem>\n,9,1001|1002,a:1001\n')
        refs = call("refs", "Item", "1001")
        hits = {(r["table"], r.get("id"), r["field"]) for r in refs}
        assert {("TbShop", 1, "item_id"), ("TbShop", 2, "bonus_id"),
                ("TbInventory", 9, "items[0]"), ("TbInventory", 9, "by_key[0].value")} <= hits, refs
        assert any(r["table"] == "TbBundleReward" and r["record"] == 1 and r["field"] == "item_id" for r in refs)
        assert call("refs", "Item", "0") == []
        assert call("refs", "Item", "1002", "0", "1001") == [
            {"key":"1002","references":call("refs","Item","1002")},
            {"key":"0","references":[]},{"key":"1001","references":refs}]
        write("Probe", "##var,id,loot\n##type,int,map<string:list<int>#sep=;>\n,1,a:1;2\n,2,b:3;x\n")
        for args in [("--limit","1"), ("--count",), ("1","--fields","id")]:
            err=failure("get","Probe",*args)
            assert err["fieldPath"]=="{TProbe}.loot[0].value[1]" and err["elementValue"]=="x" and err["value"]=="b:3;x",err
        write("Probe","##global,##type,\nlimit,int,3\nname,int#ref=TbUnknown,1\n")
        err=failure("info","Probe")
        assert (err["file"],err["row"],err["column"],err["rawType"])==("Probe.csv",3,2,"int#ref=TbUnknown"),err
        (data/"Probe.csv").unlink()
        book=Workbook()
        sheet=book.active
        sheet.title="BadSheet"
        sheet.append(["##var","id","rate"])
        sheet.append(["##type","int","int??"])
        book.save(data/"Bad.xlsx")
        book.close()
        err=failure("list")
        assert (err["file"],err["sheet"],err["row"],err["column"],err["rawType"])==("Bad.xlsx","BadSheet",2,3,"int??"),err
        (data/"Bad.xlsx").unlink()
        for option in ["--listTables", "--describe", "--query", "--id",
                       "-v", "--verbose", "-i", "--includeTag", "-e", "--excludeTag",
                       "-g", "--group", "-o", "--outputTable", "--defineGroup", "--dataVersion", "--variant"]:
            assert failure(option, "Item")["category"] == "cli"
        for target in ["cs-bin", "cs-dotnet-json", "typescript-bin", "typescript-json",
                       "javascript-bin", "javascript-json", "gdscript-json"]:
            assert failure("-c", target)["target"] == target
        for lang in ("cs", "ts", "js", "gd"):
            assert failure("-c", "gd", lang + "-json")["target"] == lang + "-json"
        assert failure("-d", "bin", "json")["expected"] == ["bin"]
        for arg in ("json.compact=false", "json.fileExt=txt", "compact=true", "json.outputDataDir=Gen/json",
                    "fileEncoding=utf8", "ts.fileEncoding=utf-16le", "lineEnding=crlf", "code.lineEnding=lf",
                    "dataExporter=null", "outputSaver=null", "bin.outputSaver=null",
                    "outputSaver.cleanUpOutputDir=false", "pathValidator.rootDir=.",
                    "tableNameFormat=Config{0}", "valueTypeNameFormat=Row{0}",
                    "tableImporter.tableNameFormat=Config{0}", "filePattern=#(.*)"):
            assert failure("-c", "ts", "-x", arg)["category"] == "cli"
        bad_vec = failure("-c", "cs", "-x", "cs.vector=godot")
        assert bad_vec["code"] == "error.cli.invalid_option" and bad_vec["expected"] == ["dotnet", "unity"]
        assert failure("-c", "ts", "-x", "outputCodeDr=bad")["option"] == "outputCodeDr"
        assert failure("-c", "ts", "-x", "ts.outputCodeDr=bad")["option"] == "ts.outputCodeDr"
        assert not (root / "Gen").exists()
        call("-d", "bin")
        before = {p: p.read_bytes() for p in (root / "Gen").rglob("*") if p.is_file()}
        assert before
        (root / "Empty").mkdir()
        assert call("list", "--dataDir", "Empty") == []
        assert call("schema", "--dataDir", "Empty")["tables"] == []
        for args in [("-d", "bin"), ("-c", "ts"), ("-d", "bin", "--dryRun")]:
            err = failure("--dataDir", "Empty", *args)
            assert err["code"] == "error.schema.no_tables" and Path(err["dataDir"]) == root / "Empty"
        for meta in ("__tables__.csv", "__beans__.csv", "__enums__.csv"):
            meta_dir = root / ("Meta_" + meta.split(".")[0])
            meta_dir.mkdir()
            (meta_dir / meta).write_text("##var,full_name\n,X\n", encoding="utf8")
            assert failure("--dataDir", str(meta_dir))["code"] == "error.schema.unsupported_definition_file"
        for header, code in [
            ("##var#mode=list,id", "error.schema.invalid_header_attr"),
            ("##var#output=custom,id", "error.schema.invalid_header_attr"),
            ("##var#grp=c,id", "error.schema.invalid_header_attr"),
            ("##var#index=id+val,id,val", "error.schema.map_multi_index"),
        ]:
            bad_a1 = root / "BadA1"
            bad_a1.mkdir(exist_ok=True)
            (bad_a1 / "T.csv").write_text(f"{header}\n##type,int,int\n,1,2\n", encoding="utf8")
            assert failure("--dataDir", "BadA1")["code"] == code
        write("Broken", '##var,id,a,b,c\n##type,int,int,int#range=[0..3],string#set=COMMON|RARE\n,1,x,8,INVALID\n,2,y,2,COMMON\n')
        assert call("get", "Shop", "1")[0]["item_id"] == 1001
        assert call("refs", "Item", "1001") == refs
        report = call("-d", "bin", error=True)
        errors = {(r["row"], r["field"]): r for r in report["errors"]}
        assert report["errorCount"] == 4 and all(e["hint"] for e in errors.values()), errors
        assert errors[3, "a"]["expectedType"] == "int" and errors[3, "b"]["expected"] == "[0..3]"
        assert errors[3, "c"]["expected"] == ["COMMON", "RARE"]
        assert {p: p.read_bytes() for p in (root / "Gen").rglob("*") if p.is_file()} == before
        write("Broken", "##var,id\n##type,int\n" + ",bad\n" * 51)
        report = call(error=True)
        assert report["errorCount"] == 50 and report["truncated"] is True
        assert all(e["code"] == "error.data.parse_failed" for e in report["errors"])
        write("Broken", '##var,id\n##type,int\n,"unterminated')
        assert call("get", "Item", "1001")[0]["id"] == 1001
        failure("get", "Broken")
        write("Broken", "##var,id\n##type,int\n,1\n")
        write("Alpha", "##var,id,beta\n##type,int,int#ref=TbBeta\n,-1,1\n")
        write("Beta", "##var,id,alpha\n##type,int,int#ref=TbAlpha\n,1,-1\n")
        assert call("get", "Alpha", "-1")[0]["beta"] == 1
        assert call("refs", "Alpha", "-1") == [{"table": "TbBeta", "id": 1, "field": "alpha"}]
        write("Beta", "##var,id,alpha\n##type,int,int#ref=TbAlpha\n,bad,-1\n")
        report = call("get", "Alpha", error=True)
        assert report["errorCount"] == 1 and report["errors"][0]["field"] == "id"
        book = Workbook()
        for name, value in [("First", 5), ("Second", "bad")]:
            sh = book.create_sheet(name)
            sh.append(["##var", "id", "price"])
            sh.append(["##type", "int", "int"])
            sh.append([None, 1, value])
        book.save(data / "prices.xlsx")
        book.close()
        assert call("get", "First", "1") == [{"id": 1, "price": 5}]
        assert failure("get", "Second")["sheet"] == "Second"

        # Exercise Excel sheets with ##global, ##type-before-##var, helper columns and ignored _files.
        excel_dir = root / "Excel"
        excel_dir.mkdir()
        options = ["--dataDir", "Excel"]
        (excel_dir / "_unused.xlsx").write_bytes(b"not a workbook")
        book = Workbook()
        plan = book.active
        plan.title = "Plan"
        plan.append(["##type", "int", "int"])
        plan.append(["##var", "id", "type"])
        plan.append(["##", "ID", "类型"])
        plan.append([None, 1, 2])
        plan.append([None, 2, 3])
        plan.append([None, None, None, 999])
        glb = book.create_sheet("Global")
        glb.append(["##global", "##type", "##", None])
        glb.append(["limit", "int", "上限", 42])
        skill = book.create_sheet("SkillType")
        skill.append(["##type", "int"])
        skill.append(["##var", "t_skill_type"])
        skill.append([None, 1])
        book.save(excel_dir / "Plans.xlsx")
        book.close()
        assert call(*options)["records"] == 4
        assert call("get", "Global", *options) == [{"limit": 42}]
        assert call("get", "Plan", *options) == [{"id": 1, "type": 2}, {"id": 2, "type": 3}]
        assert call(*options, "-c", "ts", "-x", "outputDataDir=ExcelBin", "outputCodeDir=ExcelTS")["tables"] == 3
        assert call(*options, "-c", "cs", "-x", "cs.vector=unity", "--dryRun")["tables"] == 3
        assert failure(*options, "-c", "cs", "--fieldNaming", "PascalCase", "--dryRun")["code"] == "error.def.field.csharp_name_conflict"
        assert call("info", "Plan", *options)["bean"] == "TPlan"

        records = root / "Records"
        (records / "battle").mkdir(parents=True)
        (records / "Guide.csv").write_text("##var,id\n##type,int\n,1\n", encoding="utf8")
        chapter = records / "battle/#TbChapter.csv"
        chapter.write_text("##var,id,title\n##type,int,string\n,1,序章\n", encoding="utf8")
        scope = ["--dataDir", "Records"]
        schema = call("schema", *scope)
        assert {t["fullName"]: t["valueType"] for t in schema["tables"]} == {
            "TbGuide": "TGuide", "battle.TbChapter": "battle.TChapter"}
        chapter.write_text("##var,id\n##type,int\n,bad\n", encoding="utf8")
        assert failure("get", "battle.Chapter", *scope)["fieldPath"].endswith("TChapter}.id")

        names = root / "Names"
        names.mkdir()
        source = names / "Entry.csv"
        source.write_text("##var,item_id,maxHTTPCount\n##type,int,int\n,1,2\n", encoding="utf8")
        targets = ["--dataDir", "Names", "--out", "Gen/names", "-c", "cs", "ts", "js", "gd"]
        output = root / "Gen/names"
        for flags, key, field in [
            ([], "item_id", "maxHTTPCount"),
            (["--fieldNaming=original"], "item_id", "maxHTTPCount"),
            (["--fieldNaming", "camelCase"], "itemId", "maxHTTPCount"),
            (["--fieldNaming", "PascalCase"], "ItemId", "MaxHTTPCount"),
            (["--fieldNaming", "snake_case"], "item_id", "max_http_count"),
        ]:
            call(*targets, *flags)
            assert (output / "bin/tbentry.bin").read_bytes() == bytes([1, 1, 2])
            for lang, receiver in [("cs", "v"), ("js", "row"), ("ts", "row"), ("gd", "row")]:
                code = "\n".join(p.read_text(encoding="utf8") for p in (output / lang).rglob("*." + lang))
                assert f"{receiver}.{key}" in code and f".{field} =" in code, (lang, flags)
        assert call("get", "Entry", "1", "--dataDir", "Names", "--fieldNaming", "camelCase") == [
            {"item_id": 1, "maxHTTPCount": 2}]
        bad = failure(*targets, "--fieldNaming", "default")
        assert bad["code"] == "error.cli.invalid_field_naming" and bad["value"] == "default"
        assert "language" in bad["expected"] and "default" not in bad["expected"]
        for field, code in [("itemId", "field_name_conflict"), ("_1", "invalid_field_name"),
                            ("Class", "field_preserved_keyword")]:
            source.write_text(f"##var,item_id,{field}\n##type,int,int\n,1,2\n", encoding="utf8")
            assert failure(*targets, "--fieldNaming", "camelCase", "--dryRun")["code"] == "error.codegen." + code
        print(f"{calls} Agent CLI checks passed")


def check_csv_and_outputs(root, call, failure):
    data = root / "Csv"
    data.mkdir()
    selected = ("--dataDir", "Csv")
    item, shop = data / "Item.csv", data / "Shop.csv"
    payload = (b'##var,id,name,#note\n##type,int,string,\n#comment,,,\n\n,1," a,b""c\nd ",\n'
               b',2, two ,\n,3,"three",\n\n')
    item.write_bytes(payload)
    ignored = data / "node_modules" / "Bad.csv"
    ignored.parent.mkdir()
    ignored.write_bytes(b"invalid")
    shop.write_bytes(b"##var,id\n##type,int\n,1,extra\n")
    for args in [(), ("get", "Shop"), ("format",), ("-c", "ts", "--out", "Invalid")]:
        e = failure(*args, *selected)
        assert (e["code"], e["row"], e["column"]) == ("error.data.extra_column", 3, 3), e
    assert not (root / "Invalid").exists() and item.read_bytes() == payload
    shop.write_bytes(b"##var,id\n##type,int\n,1,\xff\n")
    assert failure("format", *selected)["code"] == "error.data.encoding"
    assert item.read_bytes() == payload
    shop.write_bytes(b"##var,id,items,links,labels,other,empty\n"
                     b"##type,int,list<ref<Item>>,map<ref<Item>:ref<Item>>,map<string:string>#kvsep=:,ref<Item?>,ref<Item>?\n"
                     b",1,1|2,2=1,x=y:hello,,,\n")
    before = call("get", "Item", *selected)
    assert before[0]["name"] == ' a,b"c\nd ' and before[1]["name"] == "two"
    assert call("format", "--dryRun", *selected)["updated"] == 2 and item.read_bytes() == payload
    assert call("format", *selected)["updated"] == 2
    assert item.read_bytes() == b"\xef\xbb\xbf" + payload.replace(b'"three"', b'three').replace(b"\n", b"\r\n")
    assert ignored.read_bytes() == b"invalid"
    assert call("format", *selected)["unchanged"] == 2
    assert before == call("get", "Item", *selected)
    row = call("get", "Shop", *selected)[0]
    assert row["items"] == [1, 2] and row["links"] == [[2, 1]] and row["labels"] == [["x=y", "hello"]]
    assert len(call("refs", "Item", "1", *selected)) == 2
    for opt, value, code in [("--fields", "missing", "invalid_projection"), ("--where", "bad=x", "invalid_filter_field"),
                             ("--where", "items=x", "invalid_filter_type")]:
        e = failure("get", "Shop", opt, value, *selected)
        assert e["table"] == "TbShop" and e["option"] == opt and e["code"] == "error.cli." + code
    for args in [("format", "-c", "ts"), ("format", "-t", "c"), ("-c", "ts", "--unity"),
                 ("-c", "cs", "ts", "--file", "file"), ("--ext", "bytes"), ("-c", "ts", "--codeOnly", "--ext", "dat"),
                 ("-c", "cs", "--unity", "-x", "cs.vector=dotnet"), ("-c", "ts", "--file", "a", "-x", "ts.outputFile=b"),
                 ("-d", "bin", "--noClean", "-x", "bin.cleanUpOutputDir=true")]:
        assert failure(*args, *selected)["category"] == "cli"
    assert failure("-t", "clinet", *selected)["code"] == "error.cli.invalid_target"
    for args in [("--ext", ".CSV"), ("-x", "bin.fileExt=test.Xlsx")]:
        assert failure("-d", "bin", *args, *selected)["code"] == "error.cli.invalid_extension"
    assert failure("-c", "ts", "--file", "x.Csv", *selected)["code"] == "error.output.input_conflict"
    args = ("-c", "ts", "--file", "Config.ts", "--ext", "bytes", "--out", "Build", *selected)
    assert call(*args, "-t", "c")["created"] == 3
    assert call(*args, "-t", "client")["reused"] == 2
    binary = root / "Build/bin/tbshop.bytes"
    original = binary.read_bytes()
    for extra in [(), ("--dryRun",)]:
        assert failure(*args, "-t", "s", *extra)["code"] == "error.output.group_conflict"
    assert binary.read_bytes() == original and (root / "Build/ts/Config.ts").exists()
    item.write_bytes(item.read_bytes().replace(b",int,", b",string,"))
    assert call(*args, "-t", "c")["reused"] == 0 and binary.read_bytes() != original
    call("-d", "bin", *selected, "--out", "Build", "-t", "c", "--noClean")
    assert binary.exists()
    assert call("-d", "bin", *selected, "--out", "Build", "-t", "c")["deleted"] == 2
    for invalid, code in [("ref<Shop>", "ref_cycle"), ("map<int:int>#kvsep=|", "separator_conflict"),
                          ("map<int:int>#kvsep=", "invalid_kvsep"), ("int#kvsep=:", "invalid_kvsep")]:
        shop.write_text(f"##var,id,value\n##type,int,{invalid}\n" if invalid != "ref<Shop>" else "##var,id\n##type,ref<Shop>\n", encoding="utf8")
        assert failure(*selected)["code"] == "error.schema." + code
