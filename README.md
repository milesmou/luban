# Luban

[![license](https://img.shields.io/badge/license-MIT-blue.svg?style=flat-square)](./LICENSE)

Luban 是主要面向 AI Agent 和自动化流程的单文件游戏配置工具，基于 [focus-creative-games/luban](https://github.com/focus-creative-games/luban) v5.2.0 开发。正式构建使用 Go，程序内置模板和表格读取逻辑，运行时不需要安装 Go 或 .NET。

[构建说明](./go/README.md) · [兼容性审计](./tests/compatibility.md) · [回归测试](./tests/README.md)

[Agent 操作规范](AGENTS.md) · [命令与迁移指南](docs/Agent使用说明文档.md) · [数据表配置手册](docs/数据表配置说明文档.md)

## Agent 从哪里开始

- 维护现有项目时先运行 `luban list` 或 `luban info 表名`。只需查值时传主键，浏览大表时加 `--limit`。
- 新建项目从下面的单表示例开始。修改工具前先读 [AGENTS.md](AGENTS.md) 的开发规范。
- 正常业务调用只解析 JSON。退出码 0 读取 stdout，退出码 1 读取 stderr。

## 快速上手

[下载发布包](https://github.com/milesmou/luban/releases/latest)。Windows x64 使用 `luban.exe`，macOS arm64 使用 `luban`。将程序加入 PATH 后，在项目根目录创建 `Data/#Item.csv`，用 UTF-8 保存以下内容。

```csv
##var,id,title,price
##type,int,string,"int#range=[0,9999]"
,1001,木剑,20
,1002,药水,50
```

```bash
luban info Item
luban get Item 1001 1002
luban get Item --where price=20 --limit 10
luban refs Item 1001
luban -t client -c ts
```

最后一条命令校验全部表，生成 `Gen/client/ts/schema.ts` 和 `Gen/client/bin/tbitem.bin`。只需校验时运行 `luban`。`luban schema` 将完整结构写入标准输出。调用失败时从标准错误读取 JSON 诊断。

## 支持范围

| 输入或目标 | 支持内容 |
| --- | --- |
| 数据源 | UTF-8 CSV、Excel XLSX，每个有效工作表独立成表 |
| Bin | `cs`、`ts`、`js`。JS 和 TS 内置 ByteBuf，无需 DOM 或 TextDecoder |
| JSON | `cs-json`、`ts-json`、`js-json`、`gd` |
| 数据导出 | `-d bin` 或 `-d json`。指定代码目标时自动推断 |
| 运行时 | 全量加载、懒加载、卸载、版本校验，JS 和 TS 支持异步加载 |

旧脚本需将生成目标和默认代码目录改为短名，查询改用子命令。详见[迁移表](docs/Agent使用说明文档.md#5-旧脚本迁移)。

## 从源码构建

使用 Go 1.24 或更新版本和 Python 3.12。打包脚本只依赖 Python 标准库，以下示例从 Windows 仓库根目录运行。

```powershell
python -X utf8 scripts/package.py
./go/bin/luban.exe --help
```

两个平台的程序和合并压缩包 `luban.zip` 均写入 `go/bin/`。首次从旧版迁移时建议先运行 `--dryRun`，检查输出路径与增量清单。工具源码和模板位于 [go/](go/README.md)。构建工具无需 .NET。生成的 C# 代码由下游项目编译，相关运行时文件和验证方式见[测试说明](tests/README.md)。

## GitHub Actions 发布

**Release Go** 在 Linux 上交叉编译两个平台的程序，并生成一个 `luban.zip`。压缩包根目录包含 Windows x64 程序 `luban.exe`、macOS arm64 程序 `luban`、`Agent使用说明文档.md` 和 `数据表配置说明文档.md`。Linux 打包时检查程序架构和执行权限。Windows 解压后运行回归测试，通过后发布，无需 macOS 运行器。

- 推送以 `v` 开头的标签（如 `v1.0.1`）会自动发布到 GitHub Releases。
- 手动运行时，留空 `release_tag` 仅生成 Actions 构建产物。填写已有的 `v` 开头标签可重新构建并发布该标签。
- 如果 Release 已存在，只替换 `luban.zip`，保留发布说明和其他附件。

## 致谢与许可

本项目衍生自 Code Philosophy 的开源项目 [Luban](https://github.com/focus-creative-games/luban)，遵循 [MIT License](./LICENSE)。
