"""Black-box checks for Agent commands, data isolation and output safety."""
import json
from pathlib import Path
import subprocess
import tempfile

from openpyxl import Workbook

from compat import example_files


def check_agent(exe):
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
            (data / ("#" + name + ".csv")).write_text(text, encoding="utf8")

        # Follow the standalone first-table walkthrough with the actual CSV
        # from the manual. Commands are fixed here, never executed from Markdown.
        sample = root / "Sample"
        (sample / "Data").mkdir(parents=True)
        (sample / "Data" / "#Level.csv").write_bytes((data / "#Level.csv").read_bytes())
        selected = ["--dataDir", "Sample/Data"]
        level = call("info", "Level", *selected)
        assert level["bean"] == "TLevel"
        assert level["name"] == "TbLevel" and level["key"] == "id" and level["fields"]["exp"] == "int"
        assert call("get", "Level", "2", *selected) == [{"id": 2, "exp": 250}]
        stats = call("-c", "cs", *selected, "-x", "outputCodeDir=Sample/Gen/all/cs",
                     "outputDataDir=Sample/Gen/all/bin")
        assert stats["tables"] == 1 and stats["records"] == 2
        assert (sample / "Gen/all/cs/TLevel.cs").is_file()
        assert (sample / "Gen/all/cs/TbLevel.cs").is_file()
        assert (sample / "Gen/all/bin/tblevel.bin").is_file()
        preview = call("-t", "client", "-c", "ts", "--dryRun")
        paths = {Path(c["path"]).as_posix() for c in preview["changes"]}
        assert {"Gen/client/ts/schema.ts", "Gen/client/bin/tbitem.bin"} <= paths
        assert not (root / "Gen").exists()

        item, shop, buff = call("info", "Item", "Shop", "Buff")
        assert item == call("info", "Item")
        assert item["enums"]["Quality"] == {"COMMON": 1, "RARE": 2}
        assert "beans" not in item and "enums" not in shop
        assert shop["dependencies"] == ["TbItem"]
        assert buff["parents"]["Heal"] == "Effect" and "duration" in buff["beans"]["Heal"]
        assert "Reward" not in buff["beans"]
        assert [r["id"] for r in call("get", "Item", "1002", "9999", "1001")] == [1002, 1001]
        assert call("get", "Item", "--where", "quality=稀有") == call("get", "Item", "1002")
        assert call("get", "Item", "--where", "quality=RARE", "--where", "price=20") == []
        assert call("get", "Item", "--offset", "1", "--limit", "1")[0]["id"] == 1002
        assert call("get", "Item", "--limit", "0") == []
        assert call("get", "Item", "--offset", "200") == []
        assert call("get", "Item", "--where", "note=null")[0]["id"] == 1001
        failure("get", "Item", "--where", "price=20", "-t", "client")
        failure("get", "Item", "--where", "x")
        failure("get", "Item", "--limit", "-1")
        failure("get", "Item", "--offset", "x")
        failure("info", "Item", "--limit", "1")
        failure("refs", "Item")
        failure("info", "Item", "Missing")
        assert failure("info", "Itme")["table"] == "Itme"
        write("Inventory", '##var,id,items,by_key\n##type,int,"(list#sep=|),int#ref=TbItem","(map#sep=|),string,int#ref=TbItem"\n,9,1001|1002,a|1001\n')
        refs = call("refs", "Item", "1001")
        hits = {(r["table"], r.get("id"), r["field"]) for r in refs}
        assert {("TbShop", 1, "item_id"), ("TbShop", 2, "bonus_id"),
                ("TbInventory", 9, "items[0]"), ("TbInventory", 9, "by_key[0].value")} <= hits, refs
        assert any(r["field"].endswith(".item_id") for r in refs)
        assert call("refs", "Item", "0") == []
        for option in ["--listTables", "--describe", "--query", "--id"]:
            assert failure(option, "Item")["category"] == "cli"
        for target in ["cs-bin", "cs-dotnet-json", "typescript-bin", "typescript-json",
                       "javascript-bin", "javascript-json", "gdscript-json"]:
            assert failure("-c", target)["target"] == target
        for lang in ("cs", "ts", "js", "gd"):
            assert failure("-c", "gd", lang + "-json")["target"] == lang + "-json"
        assert failure("-d", "bin", "json")["expected"] == ["bin"]
        for arg in ("json.compact=false", "json.fileExt=txt", "compact=true", "json.outputDataDir=Gen/json"):
            assert failure("-c", "ts", "-x", arg)["category"] == "cli"
        assert failure("-c", "ts", "-x", "outputCodeDr=bad")["option"] == "outputCodeDr"
        assert failure("-c", "ts", "-x", "ts.outputCodeDr=bad")["option"] == "ts.outputCodeDr"
        assert failure("--variant", "TbNotic=en")["variant"] == "TbNotic"
        assert failure("--variant", "TbNotice=eng")["expected"] == ["en"]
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
        write("Broken", '##var,id,a,b,c\n##type,int,int,"int#range=[0,3]",Quality\n,1,x,8,INVALID\n,2,y,2,COMMON\n')
        assert call("get", "Shop", "1")[0]["item_id"] == 1001
        assert call("refs", "Item", "1001") == refs
        report = call("-d", "bin", error=True)
        errors = {(r["row"], r["field"]): r for r in report["errors"]}
        assert report["errorCount"] == 4 and all(e["hint"] for e in errors.values()), errors
        assert errors[3, "a"]["expectedType"] == "int" and errors[3, "b"]["expected"] == "[0,3]"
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
        # Exercise mixed automatic and explicit Excel inputs in a clean directory.
        legacy = root / "Excel"
        legacy.mkdir()
        options = ["--dataDir", "Excel"]
        (legacy / "_unused.xlsx").write_bytes(b"not a workbook")
        (legacy / "__tables__.csv").write_text(
            "##var,full_name,value_type,mode,read_schema_from_file,input\n"
            ",TbGlobal,TGlobal,one,true,_Global.xlsx\n"
            ",TbPlan,Plan,map,true,Plan@Plans.xlsx\n", encoding="utf8")
        config = Workbook()
        config.active.append(["##var#column", "##type", "##", None])
        config.active.append(["limit", "int", None, 42])
        config.save(legacy / "_Global.xlsx")
        config.close()
        book = Workbook()
        plan = book.active
        plan.title = "Plan"
        plan.append(["##type", "int", "int", "map,int,int"])
        plan.append(["##var", "id", "type", "scores"])
        plan.append(["##", "ID"])
        plan.append(["##var", None, None, 3, 4, 5])
        plan.merge_cells("D1:F1")
        plan.merge_cells("D2:F2")
        plan.append([None, 1, 2, 7, None, 0])
        plan.append([None, 2, 3])
        plan.append([None] * 6 + [999])
        skill = book.create_sheet("SkillType")
        skill.append(["##type", "int"])
        skill.append(["##var", "t_skill_type"])
        skill.append([None, 1])
        book.save(legacy / "Plans.xlsx")
        assert call(*options)["records"] == 4
        assert call("get", "Global", *options) == [{"limit": 42}]
        assert call("get", "Plan", *options) == [
            {"id": 1, "type": 2, "scores": [[3, 7], [5, 0]]},
            {"id": 2, "type": 3, "scores": []}]
        assert call(*options, "-c", "ts", "-x", "outputDataDir=ExcelBin", "outputCodeDir=ExcelTS")["tables"] == 3
        assert (root / "ExcelBin/tbplan.bin").read_bytes() == bytes([2, 1, 2, 2, 3, 7, 5, 0, 2, 3, 0])
        assert call(*options, "-c", "cs", "--dryRun")["tables"] == 3
        assert failure(*options, "-c", "cs", "--fieldNaming", "PascalCase", "--dryRun")["code"] == "error.def.field.csharp_name_conflict"
        assert call("info", "Plan", *options)["bean"] == "Plan"
        plan["F4"] = 3
        book.save(legacy / "Plans.xlsx")
        assert failure(*options)["row"] == 4
        plan["F4"] = None
        book.save(legacy / "Plans.xlsx")
        assert failure(*options)["column"] == 6
        book.close()
        records = root / "Records"
        (records / "battle").mkdir(parents=True)
        (records / "#Guide.csv").write_text("##var,id\n##type,int\n,1\n", encoding="utf8")
        chapter = records / "battle/#TbChapter.csv"
        chapter.write_text("##var,id,title,title@en\n##type,int,string,string\n,1,序章,Intro\n", encoding="utf8")
        scope = ["--dataDir", "Records"]
        schema = call("schema", *scope)
        assert {t["fullName"]: t["valueType"] for t in schema["tables"]} == {
            "TbGuide": "TGuide", "battle.TbChapter": "battle.TChapter"}
        assert call("get", "battle.Chapter", *scope, "--variant", "battle.TChapter.title=en")[0]["title"] == "Intro"
        assert call("info", "Guide", *scope, "-x", "valueTypeNameFormat=Row{0}")["bean"] == "RowGuide"
        chapter.write_text("##var,id\n##type,int\n,bad\n", encoding="utf8")
        assert failure("get", "battle.Chapter", *scope)["fieldPath"].endswith("TChapter}.id")

        names = root / "Names"
        names.mkdir()
        source = names / "#Entry.csv"
        source.write_text("##var,item_id,maxHTTPCount\n##type,int,int\n,1,2\n", encoding="utf8")
        targets = ["--dataDir", "Names", "-t", "names", "-c", "cs", "ts", "js", "gd"]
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
