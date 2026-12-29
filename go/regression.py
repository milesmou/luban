"""Run binary, Excel and Agent CLI regression checks against a compiled Luban executable."""
import argparse
import csv
import datetime
import json
from pathlib import Path
import re
import subprocess
import tempfile
from zipfile import ZipFile

from openpyxl import Workbook

from agent_checks import check_agent


def run(exe, cwd, *args):
    result = subprocess.run([exe, *args], cwd=cwd, capture_output=True, timeout=30)
    if result.returncode:
        raise RuntimeError((exe, args, result.stderr.decode("utf-8")))
    assert not result.stderr, result.stderr
    return json.loads(result.stdout)


def example_files(folder):
    doc = Path(__file__).resolve().parents[1] / "docs" / "数据表配置说明文档.md"
    blocks = re.findall(r"Data/([^/`]+\.csv)`\*\*\s+```csv\s+([\s\S]*?)```", doc.read_text(encoding="utf8"))
    assert len(blocks) >= 12, len(blocks)
    for name, content in blocks:
        (folder / name).write_text(content, encoding="utf8")


def formula_files(folder):
    # openpyxl writes formulas without cached results. Supply Excel-style caches
    # in the worksheet XML so the reader encounters real stored values.
    book = Workbook()
    sheet = book.active
    sheet.title = "Formula"
    sheet.append(["##var", "id", "total", "starts", "word", "flag"])
    sheet.append(["##type", "int", "int", "datetime", "string", "bool"])
    sheet.append([None, 1, "=2+3", "=DATE(2026,1,1)", '="Hi"', "=1=1"])
    sheet["D3"].number_format = "yyyy-mm-dd hh:mm:ss"
    source = folder / "_uncached.xlsx"
    book.save(source)
    book.close()
    with ZipFile(source) as src, ZipFile(folder / "cached.xlsx", "w") as dest:
        for item in src.infolist():
            data = src.read(item)
            if item.filename == "xl/worksheets/sheet1.xml":
                for cache in [b"5", b"46023", b"Hi", b"1"]:
                    data, replaced = re.subn(rb"<v(?:\s*/>|></v>)", b"<v>" + cache + b"</v>", data, count=1)
                    assert replaced == 1, data
                data = data.replace(b'r="E3"', b'r="E3" t="str"').replace(b'r="F3"', b'r="F3" t="b"')
            dest.writestr(item, data)


def edge_files(folder):
    with (folder / "#Edge.csv").open("w", encoding="utf8", newline="") as stream:
        writer = csv.writer(stream)
        writer.writerow(["##var", "id", "num", "small", "wide", "cost", "flag", "octet", "ratio", "text"])
        writer.writerow(["##type", "int", "int", "short", "long", "double", "bool", "byte", "float", "string"])
        edges = [-(2**53 - 1), -1, 0, 2**53 - 1, -(2**31), 2**31 - 1]
        for n in range(7, 50, 7):
            edges.extend([2**n - 1, 2**n])
        for i, v in enumerate(edges):
            writer.writerow(["", i + 1, v if -(2**31) <= v < 2**31 else -1,
                             [0, 127, 128, 16383, 16384, 32767, -32768][i % 7],
                             v, 3.125, "true", 255, -1.25, "中文🌙" * i])
    (folder / "battle").mkdir()
    (folder / "battle/#Text.csv").write_text("##var,id,title\n##type,int,string\n,1,欢迎\n", encoding="utf8")
    book = Workbook()
    for title in ["Gold", "Silver", "_Ignored"]:
        sheet = book.create_sheet(title)
        sheet.append(["##var", "id", "value"])
        sheet.append(["##type", "int", "string"])
        sheet.append([None, 1, title])
    book.save(folder / "Book.xlsx")
    book.close()


def check_excel(exe, root):
    work = root / "excel"
    data = work / "Data"
    data.mkdir(parents=True)

    # Cached formula evaluation
    formula_files(data)
    assert run(exe, work, "get", "Formula") == [{
        "id": 1, "total": 5, "starts": 1767196800, "word": "Hi", "flag": True,
    }]
    (data / "cached.xlsx").unlink()

    # Native Excel datetime / bool / string cells
    book = Workbook()
    sheet = book.active
    sheet.title = "Dates"
    sheet.append(["##var", "id", "day", "flag", "word"])
    sheet.append(["##type", "int", "datetime", "bool", "string"])
    sheet.append([None, 1, datetime.datetime(2026, 1, 1, 8, 15), True, " hi "])
    book.save(data / "book.xlsx")
    book.close()
    assert run(exe, work, "get", "Dates") == [{
        "id": 1, "day": 1767226500, "flag": True, "word": " hi ",
    }]

    # Excel serial dates & numeric format classification (UTC+8)
    expected_formats = {
        "yyyy-mm-dd": 1767240000,
        "hh:mm:ss": 1767240000,
        "[h]:mm:ss": None,  # elapsed duration format, not a calendar date
        '0.0 "day"': None,  # non-date number format -> float string rejected for datetime
        "mm:ss": 1767240000,
        'yyyy"年"m"月"d"日"': 1767240000,
        "[$-409]mmm-yy": 1767240000,
        "[Red]0.00": None,
        "0.00": None,
        "mm-dd-yy": 1767240000,
        "yyyy-mm-dd hh:mm:ss.000": 1767240000,
        "1904": 1893556800,
    }
    for fmt, want in expected_formats.items():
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
        res = subprocess.run([exe, "get", "Dates"], cwd=work, capture_output=True, timeout=20)
        if want is None:
            assert res.returncode == 1 and not res.stdout, (fmt, res)
            err = json.loads(res.stderr)["errors"][0]
            assert err["code"] == "error.data.parse_failed", (fmt, err)
        else:
            assert res.returncode == 0 and not res.stderr, (fmt, res)
            assert json.loads(res.stdout) == [{"id": 1, "day": want}], (fmt, res.stdout)


def check_projects(exe, root):
    for label, setup, args in [
        ("docs", example_files, []),
        ("client", example_files, ["-t", "client"]),
        ("server", example_files, ["-t", "server"]),
        ("edges", edge_files, []),
    ]:
        work = root / label
        data = work / "Data"
        data.mkdir(parents=True)
        setup(data)
        target = args[1] if len(args) >= 2 and args[0] == "-t" else "all"
        stats = run(exe, work, "-c", "cs", "ts", "js", "gd", *args)
        visible = run(exe, work, "list", *args)
        assert stats["ok"] is True and stats["tables"] >= len(visible) > 0
        bins = sorted(p.name for p in (work / "Gen" / target / "bin").glob("*.bin"))
        assert len(bins) == len(visible) and stats["created"] == len(bins) + 4, (label, bins, stats)
        if label == "server":
            assert "tbtip.bin" not in bins
        assert list((work / "Gen" / target / "cs").iterdir()) == [work / "Gen" / target / "cs" / "Schema.cs"]
        assert (work / "Gen" / target / "ts" / "schema.ts").is_file()
        assert (work / "Gen" / target / "js" / "schema.js").is_file()
        assert (work / "Gen" / target / "gd" / "schema.gd").is_file()

    # Verify raw UTF-8 emoji output on edges fixture
    edge_rows = run(exe, root / "edges", "get", "Edge", "2")
    assert edge_rows[0]["text"] == "中文🌙"
    assert run(exe, root / "edges", "get", "Gold") == [{"id": 1, "value": "Gold"}]


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("exe", type=Path)
    args = parser.parse_args()
    exe = args.exe.resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix="luban-regression-") as tmp:
        root = Path(tmp)
        check_excel(exe, root)
        check_projects(exe, root)
    print("Excel and project regression checks passed")
    check_agent(exe)


if __name__ == "__main__":
    main()
