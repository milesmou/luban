"""Compare two independent Luban executables in isolated temporary directories."""
import csv
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile

from openpyxl import Workbook
from zipfile import ZipFile


def run(exe, cwd, *args):
    result = subprocess.run([exe, *args], cwd=cwd, capture_output=True, timeout=30)
    if result.returncode:
        raise RuntimeError((exe, args, result.stderr.decode("utf-8")))
    assert not result.stderr, result.stderr
    return json.loads(result.stdout)


def example_files(folder):
    doc = Path(__file__).resolve().parents[1] / 'docs' / '数据表配置说明文档.md'
    blocks = re.findall(r'Data/([^/`]+\.csv)`\*\*\s+```csv\s+([\s\S]*?)```', doc.read_text(encoding='utf8'))
    assert len(blocks) >= 19
    for name, content in blocks:
        (folder / name).write_text(content, encoding='utf8')


def formula_files(folder):
    # openpyxl writes formulas without cached results. Supply Excel-style caches
    # in the worksheet XML so both readers encounter the same stored values.
    book = Workbook()
    sheet = book.active
    sheet.title = 'Formula'
    sheet.append(['##var', 'id', 'total', 'starts', 'word', 'flag'])
    sheet.append(['##type', 'int', 'int', 'datetime', 'string', 'bool'])
    sheet.append([None, 1, '=2+3', '=DATE(2026,1,1)', '="Hi"', '=1=1'])
    sheet['D3'].number_format = 'yyyy-mm-dd hh:mm:ss'
    source = folder / '_uncached.xlsx'
    book.save(source)
    book.close()
    with ZipFile(source) as src, ZipFile(folder / 'cached.xlsx', 'w') as dest:
        for item in src.infolist():
            data = src.read(item)
            if item.filename == 'xl/worksheets/sheet1.xml':
                for cache in [b'5', b'46023', b'Hi', b'1']:
                    assert b'<v></v>' in data
                    data = data.replace(b'<v></v>', b'<v>' + cache + b'</v>', 1)
                data = data.replace(b'r="E3"', b'r="E3" t="str"').replace(b'r="F3"', b'r="F3" t="b"')
            dest.writestr(item, data)


def inheritance_files(folder):
    (folder / "__beans__.csv").write_text("""##var,full_name,parent,valueType,sep,alias,comment,tags,group,[*fields,,,,,,*fields]
##var,,,,,,,,,name,alias,type,group,comment,tags,variants
,Effect,,false,:,,,,,duration,,int,,,,
,Heal,Effect,false,:,,,,,hp,,int,,,,
,Pulse,Heal,false,,,,,,period,,int,,,,
,Boost,Effect,false,,,,,,speed,,int,,,,
""", encoding="utf8")
    (folder / "#Buff.csv").write_text("""##var,id,effect,healing,effects
##type,int,Effect,Heal,"(list#sep=|),Effect"
,1,Pulse:2:5:8,Pulse:1:2:3,Pulse:2:5:8|Boost:3:4
""", encoding="utf8")


def edge_files(folder):
    with (folder / '#Edge.csv').open('w', encoding='utf8', newline='') as stream:
        writer = csv.writer(stream)
        writer.writerow(['##var', 'id', 'num', 'small', 'wide', 'cost', 'flag', 'octet', 'ratio', 'text'])
        writer.writerow(['##type', 'int', 'int', 'short', 'long', 'double', 'bool', 'byte', 'float', 'string'])
        edges = [-(2**53-1), -1, 0, 2**53-1, -2**31, 2**31-1]
        for n in range(7, 50, 7):
            edges.extend([2**n-1, 2**n])
        for i, v in enumerate(edges):
            writer.writerow(['', i+1, v if -2**31 <= v < 2**31 else -1,
                             [0, 127, 128, 16383, 16384, 32767, -32768][i % 7],
                             v, 3.125, 'true', 255, -1.25, '中文🌙' * i])
    (folder / 'battle').mkdir()
    (folder / 'battle/#Text.csv').write_text('##var,id,title,title@en\n##type,int,string,string\n,1,欢迎,Hi\n', encoding='utf8')
    book = Workbook()
    for title in ['Gold', 'Silver', '_Ignored']:
        sheet = book.create_sheet(title)
        sheet.append(['##var', 'id', 'value'])
        sheet.append(['##type', 'int', 'string'])
        sheet.append([None, 1, title])
    book.save(folder / 'Book.xlsx')
    book.close()


def compare(exes, root, options):
    def both(*args):
        left, right = [run(exe, root, *args, *options) for exe in exes]
        if args and args[0] == "info":
            # Older clients lack these additive fields. Verify new entries against
            # the already compared schema, and still compare every original field.
            for key in ("beans", "enums", "parents"):
                if key in right and key not in left:
                    for name, value in right.pop(key).items():
                        if key == "parents":
                            assert beans[name]["parent"] == value
                        elif key == "beans":
                            assert {f["name"]: f["type"] for f in beans[name]["fields"]} == value
                        else:
                            assert {i["name"]: i["value"] for i in enums[name]["items"]} == value
        if left != right:
            if args == ('schema',):
                for key in left:
                    if left[key] != right.get(key):
                        print('Schema mismatch', key)
                        if isinstance(left[key], list):
                            for x, y in zip(left[key], right[key]):
                                if x != y:
                                    print(x, y)
                                    break
                        break
            raise AssertionError((args, options, str(left)[:250], str(right)[:250]))
        return left

    both()
    schema = both('schema')
    beans = {b['fullName']: b for b in schema['beans']}
    enums = {e['fullName']: e for e in schema['enums']}
    tables = both('list')
    for table in tables:
        both('info', table['name'])
        both('get', table['name'])
    outputs = []
    for exe, directory in zip(exes, ['original', 'candidate']):
        run(exe, root, '-d', 'bin', 'json', '-x', f'bin.outputDataDir={directory}/bin',
            f'json.outputDataDir={directory}/json', *options)
        base = root / directory
        outputs.append({p.relative_to(base): p.read_bytes() for p in base.glob('*/*')
                        if not p.name.startswith('.')})
    left, right = outputs
    assert len(left) == 2 * len(tables)
    assert left.keys() == right.keys(), (left.keys(), right.keys())
    for name in left:
        assert left[name] == right[name], (options, name, left[name][:80], right[name][:80])
    print('OK', options, len(tables), 'tables', flush=True)


if __name__ == '__main__':
    original, candidate = map(lambda v: Path(v).resolve(strict=True), sys.argv[1:])
    assert original != candidate
    for make, scenarios in [
        (example_files, [[], ['-t', 'client'], ['-t', 'server'], ['--variant', 'TbNotice=en'],
                         ['-i', 'dev'], ['-e', 'live']]),
        (inheritance_files, [[]]),
        (formula_files, [[]]),
        (edge_files, [[], ['--variant', 'battle.Text.title=en']]),
    ]:
        for args in scenarios:
            with tempfile.TemporaryDirectory(prefix='luban-compat-') as directory:
                root = Path(directory)
                (root / 'Data').mkdir()
                make(root / 'Data')
                compare([original, candidate], root, args)
