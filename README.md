# Luban

[![license](https://img.shields.io/badge/license-MIT-blue.svg?style=flat-square)](./LICENSE)

Luban 是面向 AI Agent 与自动化流程的单文件游戏配置工具，基于 [focus-creative-games/luban](https://github.com/focus-creative-games/luban) v5.2.0 开发。正式构建使用 Go，内置模板与表格读取逻辑，零元定义表，运行时无需安装 Go 或 .NET。

- [命令使用指南](docs/Agent使用说明文档.md)
- [数据表配置手册](docs/数据表配置说明文档.md)

## 安装

通过 npm 安装，会自动按当前系统架构仅下载对应的平台二进制包（支持 `win32-x64`、`darwin-arm64`、`darwin-x64`、`linux-x64`、`linux-arm64`），并随包附带 `docs/` 两份中文手册：

```bash
npm install -D @milesmou/luban
```

> 如需在 CI 或本机指定自定义可执行文件，可设置环境变量 `LUBAN_BIN`。除 npm 外，GitHub Releases 也会随版本附带包含 Windows x64、macOS arm64 可执行文件及两份中文手册的 `luban.zip`。

## 快速上手

可以将 [_examples](./_examples) 内的 CSV 复制到空的 `Data/` 目录，也可以在项目根目录创建 `Data/Item.csv`（UTF-8 BOM、CRLF 换行）：

```csv
##var,id,title,price
##type,int,string,int#range=[0..9999]
,1001,木剑,20
,1002,药水,50
```

运行查询、校验与代码生成：

```bash
npx luban --checkExcel
npx luban format --dryRun
npx luban info Item
npx luban get Item 1001 1002
npx luban get Item --where price=20 --fields id,title --limit 10
npx luban get Item --count
npx luban deps Item
npx luban refs Item 1001 1002
npx luban -t client -c ts
```

CSV 检查成功时返回 `ok: true` 和文件数 `csvFiles`，如提示自动转换风险，请在 Excel 的「从文本/CSV」导入界面将相应列指定为文本。

筛选结果只有编号 1001 的木剑，计数返回 `{"count":2}`。只有这张表时，依赖和两个键的引用列表均为空。最后一条命令会先严格校验全部表，再生成 `Gen/client/ts/schema.ts` 和 `Gen/client/bin/tbitem.bin`。失败时按 stderr 中的 `errors` 定位文件与单元格。仅校验运行 `npx luban`，导出完整结构运行 `npx luban schema`。

## 支持范围

| 项目 | 支持内容 |
| :--- | :--- |
| 数据源 | UTF-8 CSV（无需 `#` 前缀）、Excel XLSX，零元定义表，一列一字段；表头用 `##var` / `##list` / `##global` |
| 内置类型 | 标量（`bool` / `int` / `long` / `float` / `double` / `string` / `datetime`）、内置 `vec2` / `vec3`（默认 `;`）、泛型容器（`list<T>` / `set<T>` / `map<K:V>`，默认 `\|`、键值 `=`，全表免引号） |
| 代码目标 | `cs`（单文件 `Schema.cs`，`-x cs.vector=dotnet\|unity`，零 `unsafe`）、`ts`、`js`、`gd`（四门语言均输出单文件并内置 `ByteBuf`，直接支持原始字节加载，统一 UTF-8 + LF） |
| 数据导出 | 仅 `-d bin`，多语言共用同一份二进制数据 |
| 运行时能力 | 全量加载、按需懒加载、独立单表卸载，JS/TS 原生支持异步加载（`#ref` 仅用于校验与查询，生成代码保留原始外键值，四门语言完全一致） |

## 致谢与许可

本项目衍生自 Code Philosophy 的开源项目 [Luban](https://github.com/focus-creative-games/luban)，遵循 [MIT License](./LICENSE)。
