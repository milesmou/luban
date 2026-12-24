"""Run the Windows compatibility contract. The checked-in baseline is read-only."""
import argparse
import datetime
from openpyxl import Workbook
import csv
import hashlib
import json
from pathlib import Path
import subprocess
import tempfile

from agent_checks import check_agent
from compat import inheritance_files, edge_files, example_files, run

BASE = Path(__file__).with_name("baseline.json")
COLUMNS = ("category", "code", "fieldPath", "row", "column", "field", "value", "target")
CASES = [
    ("int", "1.0"), ("int", "0xff"), ("int", ""), ("int", "null"),
    ("int?", "null"), ("int?", ""), ("int?", "~"), ("bool", "yes"),
    ("bool", "2"), ("bool", "1"), ("bool", "True"), ("byte", "-1"),
    ("string", "null"), ("string?", "null"), ("string?", ""), ("string!", ""),
    ("datetime", "0"), ("datetime", "2026-01-01"), ("datetime", "2026-1-1 00:00:00"),
    ("datetime", "44600"), ("int#range=[1,3]", "4"), ("int#set=1;2", "2"),
    ("int#set=1,2", "3"), ("string#regex=^(?=a)ab$", "ab"),
    ("string#regex=^[a-z]+$", "1"), ("string#foo=1", "a"), ("list,int", "1,2"),
    ("list,int", "1|2"), ("list#sep=|,int", "1|2"), ("(list#sep=|),int", "1||2"),
    ("(list#sep=|#size=3),int", "1|2"), ("(map#sep=|),int,string", "1|x|1|y"),
    ("(set#sep=|),int", "1|1"), ("int#ref=TbTest", "2"), ("int#ref=TbMissing", "1"),
    ("int#ref=TbTest?", "0"), ("int#ref=TbTest", "1"), ("int!", "0"),
    ("float", "1.2"), ("int#range=(,5]", "1"), ("int#range=3", "1"),
    ("int#range=[1,5]", "abc"), ("bad", "1"), ("", "1"),
    ("long", "9007199254740992"), ("byte", "0xFF"), ("short", "0xffff"),
    ("string#regex=^([a-z]+)\\1$", "abcabc"), ("int?", "123"),
    ("string", '""'), ("bool", "no"), ("string#regex=^([a-z]+)\\\\1$", "abcabc"),
    ("datetime", "2025-12-15 13:30"), ("string", "A中文🌛<&>"),
    ("(map#sep=|),int,string", "1|x|2|z"),
    ("int#set=01, 2", "1"), ("int#set=1.0", "1"), ("string#set=a;b", "a"),
    ("bool#set=true", "true"), ("float#set=1", "1"), ("int#regex=1", "1"),
    ("string#range=[1,2]", "1"), ("int#size=1", "1"), ("string#size=1", "a"),
    ("int#range=[1.5,3]", "2"), ("int#range=[1, 3]", "2"), ("int#range=[3,]", "2"),
    ("float#range=[0,0.1]", "0.1"), ("(list#size=[1, 3]#sep=|),int", "1|2"),
    ("string#regex=[", "1"), ("string#regex=^..$", "🌛"), ("string#regex=^.$", "🌛"),
    ("string#regex=^🌛$", "🌛"), (r"string#regex=^\\p{L}+$", "汉字"),
    ("string#regex=(?<=foo)bar", "foobar"), ("string#regex=^(?<a>ab)\\\\k<a>$", "abab"),
    ("datetime", "2025-1-1 1"), ("datetime", "2025-1-1 00:00:00.5"),
    ("datetime", "0000-01-01"), ("datetime", "2024-02-29 23:59:59"),
    ("datetime", "2023-02-29"), ("datetime", "2025/01/01"),
    ("(list#sep=|),int", "1||2"), ("(list#sep=|),int", "1|2|"),
]


# The immutable baseline uses unprefixed record names in schema, info and diagnostics.
BASELINE_NAMES = ("-x", "valueTypeNameFormat={0}")


def probe(exe, root, *args):
    result = subprocess.run([exe, *args, *BASELINE_NAMES], cwd=root, capture_output=True, timeout=20)
    if not result.returncode:
        assert not result.stderr, result
        return json.loads(result.stdout)
    assert result.returncode == 1 and not result.stdout, result
    report = json.loads(result.stderr)
    assert report["ok"] is False and report["exitCode"] == 1 and report["errors"]
    return [{k: row[k] for k in COLUMNS if k in row} for row in report["errors"]]


def fixtures(exe, root):
    def digest(value):
        return hashlib.sha256(value).hexdigest()

    for label, setup, args in [
        ("docs", example_files, []),
        ("inheritance", inheritance_files, []),
        ("client", example_files, ["-t", "client"]),
        ("server", example_files, ["-t", "server"]),
        ("variant", example_files, ["--variant", "default=en"]),
        ("edges", edge_files, ["--variant", "battle.Text.title=en"]),
    ]:
        work = root / label
        data = work / "Data"
        data.mkdir(parents=True)
        setup(data)
        schema = run(exe, work, "schema", *args, *BASELINE_NAMES)
        yield label + "/schema", digest(json.dumps(schema, sort_keys=True).encode())
        if label == "edges":
            args = ["--variant", "battle.TText.title=en"]
        yield label + "/list", run(exe, work, "list", *args)
        run(exe, work, "-d", "bin", *args)
        files = (work / "Gen" / schema["target"] / "bin").glob("*.bin")
        yield label + "/bin", {f.name: digest(f.read_bytes()) for f in files if not f.name.startswith(".")}

    work = root / "inheritance"
    yield "inheritance/records", probe(exe, work, "get", "Buff")
    for kind,val in [("Effect","Heal:2:5"), ("Effect","Missing:2:5"), ("Heal","Boost:2:5")]:
        (work / "Data" / "#Buff.csv").write_text(
            f"##var,id,effect\n##type,int,{kind}\n,1,{val}\n", encoding="utf8")
        yield "inheritance/" + val, probe(exe, work, "get", "Buff")

    work = root / "fields"
    data = work / "Data"
    data.mkdir(parents=True)
    for kind, val in CASES:
        with (data / "#Test.csv").open("w", newline="", encoding="utf-8") as stream:
            csv.writer(stream).writerows([["##var", "id", "value"], ["##type", "int", kind], ["", 1, val]])
        yield f"field/{kind}/{val}", probe(exe, work, "get", "Test")
    (data / "#Test.csv").write_text("##var,id,val\n##type,int,int&comment=Amount&tags=tag=v\n,1,2\n", encoding="utf8")
    for args in [
        ["--invalid"], ["--id", "1"], ["list", "--dryRun"], ["get", "Test", "-1"],
        ["--dataVersion", "../bad"], ["-c", "unknown"], ["-d", "unknown"],
        ["-d", "bin", "-x", "outputDataDir=Data"],
        ["-d", "bin", "-x", "outputSaver=unknown"], ["-d", "bin", "-x", "dataExporter=unknown"],
        ["info", "Test"], ["list", "-x", "tableImporter.tableNameFormat=Config{0}"],
        ["get", "Test", "1"], ["-c", "schema-json", "--dryRun"],
    ]:
        yield "args/" + " ".join(args), probe(exe, work, *args)
    for name, kind, args in [
        ("test", "int", []), ("number", "int", ["-c", "ts", "--dryRun"]),
        ("class", "int", ["-c", "cs", "--dryRun"]),
        ("class", "int", ["-c", "js", "--dryRun"]),
        ("class", "int", ["-c", "gd", "--dryRun"]),
        ("tag", "string#ref=TbTest", []),
    ]:
        (data / "#Test.csv").write_text(f"##var,id,{name}\n##type,int,{kind}\n,1,1\n", encoding="utf8")
        # The historical test-name collision is specific to the C# target.
        flags = ["-c", "cs", "--fieldNaming", "PascalCase", "--dryRun"] if name == "test" else args
        yield f"schema/{name}/{' '.join(args)}", probe(exe, work, *flags)
    (data / "#Test.csv").write_text("##var,id,val\n##type,int,int\n,1,1\n", encoding="utf8")
    book = Workbook()
    sheet = book.active
    sheet.title = "Dates"
    sheet.append(["##var", "id", "day", "flag", "word"])
    sheet.append(["##type", "int", "datetime", "bool", "string"])
    sheet.append([None, 1, datetime.datetime(2026, 1, 1, 8, 15), True, " hi "])
    book.save(data / "book.xlsx")
    book.close()
    yield "excel/datetime", probe(exe, work, "get", "Dates")
    for fmt in ["yyyy-mm-dd", "hh:mm:ss", "[h]:mm:ss", '0.0 "day"', "mm:ss",
                'yyyy"年"m"月"d"日"', "[$-409]mmm-yy", "[Red]0.00", "0.00",
                "mm-dd-yy", "yyyy-mm-dd hh:mm:ss.000", "1904"]:
        book = Workbook()
        if fmt == "1904":
            book.epoch = datetime.datetime(1904, 1, 1)
        sheet = book.active
        sheet.title = "Dates"
        sheet.append(["##var", "id", "day"])
        sheet.append(["##type", "int", "datetime"])
        sheet.append([None, 1, 46023.50001])
        sheet["C3"].number_format = "yyyy-mm-dd" if fmt == "1904" else fmt
        book.save(data / "book.xlsx")
        book.close()
        yield "excel/" + fmt, probe(exe, work, "get", "Dates")

    work = root / "nested"
    data = work / "Data"
    data.mkdir(parents=True)
    (data / "#Nested.csv").write_text(
        '##var,id,grid,groups,pairs\n##type,int,"(list#sep=|),(list#sep=:),int",'
        '"(map#sep=|),string,(list#sep=:),int","(list#sep=|),(map#sep=:),string,int"\n'
        ',1,1:2|3:4,a|1:2|b|3:4,a:1|b:2\n', encoding="utf8")
    yield "nested/query", probe(exe, work, "get", "Nested")
    run(exe, work, "-d", "bin")
    yield "nested/bin", digest((work / "Gen/all/bin/tbnested.bin").read_bytes())
    (data / "__enums__.csv").write_text(
        "##var,full_name,comment,flags,group,tags,unique,[*items,,,,*items]\n"
        "##var,,,,,,,name,alias,value,comment,tags\n,Quality,,false,,,true,COMMON,普通,1,,\n"
        ",,,,,,,RARE,稀有,2,,\n", encoding="utf8")
    for allowed in ["COMMON,RARE", "稀有", "1", "MISSING", "3"]:
        (data / "#Gear.csv").write_text(
            f'##var,id,item_type\n##type,int,"Quality#set={allowed}"\n,1,RARE\n', encoding="utf8")
        yield "enum/" + allowed, probe(exe, work, "get", "Gear")

    groups = root / "group-check"
    groups.mkdir()
    (groups / "#Target.csv").write_text("##var#group=s,id\n##type,int\n,1\n", encoding="utf8")
    for mode, group in [("hidden", "s"), ("invalid", "")]:
        (groups / "#User.csv").write_text(
            f"##var,id,target\n##type,int,int#ref=TbTarget\n##group,,{group}\n,1,1\n", encoding="utf8")
        yield "groups/" + mode, probe(exe, groups, "info", "User", "-t", "client")
    (groups / "#User.csv").write_text(
        '##var,id,owner\n##type,int,"int#ref=TbTarget,TbUser"\n,2,1\n,3,2\n', encoding="utf8")
    yield "refs/union", probe(exe, groups, "get", "User")
    yield "refs/deps", probe(exe, groups, "info", "User")
    work = root / "tables"
    data = work / "Data"
    data.mkdir(parents=True)
    header = "##var,full_name,value_type,index,mode,group,comment,read_schema_from_file,input,output,tags,variant\n"
    default = ',TbMix,Mix,id,map,,,true,"first.csv,second.csv",,,\n'
    variant = ',TbMix,Mix,id,map,,,true,second.csv,,,"en,fr"\n'
    (data / "first.csv").write_text("##var,id,name\n##type,int,string\n,1,Hi\n", encoding="utf8")
    (data / "second.csv").write_text("##var,id,name\n##type,int,string\n,2,Hey\n", encoding="utf8")
    for i, (body, args) in enumerate([
        (default, ["info", "Mix"]), (default, ["get", "Mix"]),
        (default + variant, ["get", "Mix", "--variant", "default=fr"]),
        (default + variant, ["get", "Mix", "--variant", "default=en", "TbMix=xxx"]),
        (variant, ["list"]), (variant, ["list", "--variant", "default=xxx"]),
        (variant + variant, ["list"]), (default + default, ["list"]),
    ]):
        (data / "__tables__.csv").write_text(header + body, encoding="utf8")
        yield f"tables/{i}", probe(exe, work, *args)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("exe", type=Path)
    args = parser.parse_args()
    exe = args.exe.resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix="luban-contract-") as tmp:
        actual = dict(fixtures(exe, Path(tmp)))
    expected = json.loads(BASE.read_text(encoding="utf8"))
    # Only the retired file exporter cases are excluded from the read-only baseline.
    for key in ("client/json", "docs/json", "edges/json", "inheritance/json", "nested/json",
                "server/json", "variant/json", "encoding/0", "encoding/1", "args/-d json -x json.compact=invalid"):
        del expected[key]
    assert actual.keys() == expected.keys(), actual.keys() ^ expected.keys()
    errors = [k for k in actual if actual[k] != expected[k]]
    for k in errors:
        print(k, expected[k], actual[k])
    assert not errors, errors
    print(len(actual), "compatibility checks passed")
    check_agent(exe)


if __name__ == "__main__":
    main()
