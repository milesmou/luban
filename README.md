# Luban (NativeAOT Lite)

[![license](https://img.shields.io/badge/license-MIT-blue.svg?style=flat-square)](./LICENSE)

基于 [focus-creative-games/luban](https://github.com/focus-creative-games/luban) v5.2.0 深度精简改造的 **NativeAOT 单文件游戏配置工具**。

去除运行时反射、Scriban 模板引擎与冗余依赖后，直接编译为 **~7 MB 单文件原生可执行程序 `luban`**（无需安装 .NET Runtime，无需外部模板和配置文件，毫秒级冷启动），开箱即用且对 AI Agent 工作流高度友好。

> **主要面向 AI Agent 使用**：
> - [数据表配置说明](./docs/数据表配置说明文档.md) 提供可直接复制的 CSV 和 Excel 配表示例，随工具一起发布。
> - 随工具一同发布的 Agent 使用说明：**[docs/Agent使用说明文档.md](./docs/Agent使用说明文档.md)**（执行 `dotnet publish` 后会与 `luban` 可执行程序一同输出到发布目录 `Agent使用说明文档.md`）
> - 本仓库根目录规范入口：**[AGENTS.md](./AGENTS.md)**

---

## 核心特性

- **小游戏二进制加载**：`typescript-bin` 和 `javascript-bin` 在生成的 `schema.ts` 或 `schema.js` 中直接导出 `ByteBuf` 和 `Tables`，接收 `ArrayBuffer` 或 `Uint8Array`。内置 UTF-8 解码，无需 DOM、Node.js 或第三方运行时库。

- **运行时加载**：默认全量加载。构造管理器时传入第二个参数 `true` 可启用懒加载，支持按表预加载、查询缓存、卸载与重载。JS 和 TS 支持异步加载及批量卸载。详见 [Agent 使用说明第 6 节](./docs/Agent使用说明文档.md#6-加载生成的数据)。

- **极小单文件 NativeAOT**：全静态编译、零反射、无外部 DLL/模板依赖（Windows `win-x64` 单个 `luban.exe` 约 **6.96 MB**），第三方 NuGet 依赖仅保留 `ExcelDataReader`。
- **命令行配置**：内置默认分组与目标（`all` / `client` / `server` / `editor`），所有配置均可通过默认值 + 命令行参数控制。
- **表头自描述，免维护 `__tables__`**：
  - `.xlsx`：自动按工作表（Sheet）独立成表，直接使用 Sheet 名作为表名。
  - `.csv`：支持 `#表名[-注释].csv` 自动导入，强制 **UTF-8** 编码校验，彻底杜绝 GBK/ANSI 乱码隐患。
  - 支持在 A1 单元格直接声明 `#mode=one|list|map`、`#index=...`、`#group=...`、`#output=...`。
- **聚焦常用目标**：内置 C#、TypeScript、JavaScript、GDScript 纯 C# 代码生成器与 `bin` / `json` 导出，完整保留全部数据校验器与 `schema-json` 结构导出及 JSON 诊断。

---

## 支持范围

| 类别 | 内置支持 |
| :--- | :--- |
| **代码生成 (`-c`)** | `cs-bin`, `cs-simple-json`, `cs-dotnet-json`, `typescript-bin`, `typescript-json`, `javascript-bin`, `javascript-json`, `gdscript-json`, `schema-json` |
| **数据导出 (`-d`)** | `bin`（默认 `.bin`）、`json`（默认紧凑 `.json`） |
| **数据源 & Schema** | `.xlsx`（OpenXML）、`.csv`（强制 UTF-8，固定 `,` 分隔） |
| **数据校验器** | `ref`, `range`, `set`, `size`, `index`, `regex`, `not-default`, `path` |

---

## 自动收集与命名规则

运行 `luban --dataDir <dir>` 时，会自动扫描 `<dataDir>`：

### 1. `.xlsx` 文件（按 Sheet 独立成表）
- 扫描所有未被忽略的 `.xlsx` 文件（文件名无需 `#` 前缀），每个有效 Sheet 独立生成一张表。
- **自动忽略**：
  - 任意一级目录名、文件名或 Sheet 名以 `.`、`_`、`~` 开头；
  - Sheet 名以 `#` 开头；
  - Sheet 的 `A1` 单元格不以 `##` 开头。
- **命名映射**：Sheet 名默认匹配 `^([a-zA-Z0-9._]+)(-.*)?$`（支持 `Item`、`Item-道具表`、`battle.Skill-技能表`；若已含 `Tb` 前缀如 `TbItem` 会自动去重，不生成 `TbTbItem`）。子目录名会自动拼入命名空间。

### 2. `.csv` 文件（按文件名规则成表）
- 匹配默认正则 `#([a-zA-Z0-9-._]+)(-.*)?$`（如 `#Item.csv`、`#Item-道具表.csv`、`battle/#Skill.csv`），且 `A1` 必须以 `##` 开头。
- **强制 UTF-8**：无 BOM 或带 BOM 的 UTF-8 均支持；遇到 GBK、UTF-16 等非 UTF-8 文件将直接报错拦截。

### 3. A1 单元格表级自描述元信息（`.xlsx` / `.csv` 通用）
自动导入的表默认为 `mode=map`（以第一列为主键），可在 `A1` 用 `#key=value` 覆盖：

- **纵表单例表**（适合全局配置）：
  ```csv
  ##column#mode=one,##type,##,
  max_level,int,最大等级,100
  init_gold,int,初始金币,500
  app_title,string,标题,Demo
  ```
- **横表单例表**：`##var#mode=one,version,debug_mode`
- **联合索引列表表**：`##var#mode=list#index=uid+stage,uid,stage,points`
- **表级分组**：`##var#group=c` 或 `##var#group=c|s`
- **自定义输出文件名**：`##var#output=custom_name`

### 4. 可选全局 Schema 表
当项目需要跨表复用的自定义 `bean`、多态继承或强类型 `enum` 时，可在 `<dataDir>` 或 `<dataDir>/Defines` 下放置 `__enums__.xlsx/.csv`、`__beans__.xlsx/.csv`、`__tables__.xlsx/.csv`，工具按约定文件名自动加载。

---

## 快速上手

### 数据导出选项

- `-d bin` 默认生成 `.bin`。原项目使用 `.bytes` 时追加 `-x bin.fileExt=bytes`，自定义后缀也可带前导点。加载代码中的文件后缀应与导出设置一致。
- `-d json` 默认生成紧凑的 `.json` 数组。追加 `-x json.compact=false` 可启用换行和缩进。

### 基本用法

```bash
# 列表、结构、记录和完整 Schema
luban list
luban info Item
luban get Item 1001
luban schema

# 仅校验
luban

# 生成 C# 和二进制数据
luban -c cs-bin

# 生成客户端 TypeScript 和二进制数据
luban -t client -c typescript-bin

# 多语言、多格式并发导出
luban -c cs-bin typescript-bin javascript-json gdscript-json

# 自定义输入和输出目录
luban --dataDir Config -c cs-bin -x outputCodeDir=out/cs -x outputDataDir=out/bin
```

**旧脚本迁移。** 请移除强制加载、严格校验、增量开关、诊断格式、语言和显式 Schema 路径参数。将自定义的结构定义文件按类型改名为 `__tables__`、`__beans__` 或 `__enums__`，保留 `.csv` 或 `.xlsx` 后缀，放在输入根目录或其 `Defines` 子目录。旧参数会触发命令行错误。

默认读取当前工作目录下的 `Data`，没有该目录时读取当前目录。可用 `--dataDir <目录>` 覆盖。已有脚本若依赖扫描整个项目且存在 `Data` 子目录，请显式传入 `--dataDir .`。

- 直接运行 `luban` 会严格校验全部表，向标准输出写入 JSON 摘要，不生成文件。
- `-c` 自动匹配数据格式。多个目标共用相同格式的数据，混用 Bin 和 JSON 时各导出一份。`schema-json` 只导出结构。单独用 `-d bin` 或 `-d json` 只生成数据。
- 默认输出到工作目录下的 `Gen/<分组目标>/<代码目标或数据格式>/`。分组目标默认为 `all`。显式指定的 `-d`、`outputCodeDir` 和 `outputDataDir` 优先。
- 为兼容旧脚本，仅指定代码输出目录且省略 `-d` 和数据目录时只生成代码。要同时生成数据，可补上 `-d bin` 或 `-d json`。
- 生成运行时代码或数据时始终严格校验，失败时不写入文件。数据导出自动复用未变化的表，可用 `--dryRun` 预览。单独导出 Schema 和查询表结构不加载数据行。

### 常用命令行参数

| 参数 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `--dataDir <dir>` | 优先 `Data`，其次 `.` | 数据源根目录 |
| `-t, --target <name>` | `all` | 导出目标：`all` / `client`(`c`) / `server`(`s`) / `editor`(`e`) 或自定义名 |
| `--topModule <ns>` | `cfg` | 顶级命名空间（传 `""` 为无命名空间） |
| `--manager <name>` | `Tables` | 根表管理类名 |
| `-g, --group <g1,g2>` | 按 target 映射 | 覆盖当前目标导出的分组 |
| `-c, --codeTarget <names>` | - | 代码生成目标（可重复传入） |
| `-d, --dataTarget <names>` | 从代码目标推断 | 数据导出目标（可重复传入） |
| `-i, --includeTag <tags>` | - | 仅导出包含指定标签的记录 |
| `-e, --excludeTag <tags>` | - | 排除包含指定标签的记录 |
| `--variant <k=v>` | - | 字段/表变体设置 |
| `-o, --outputTable <names>` | - | 仅导出指定表 |
| `--timeZone <tz>` | 系统默认 | `datetime` 时区（如 `Asia/Shanghai`） |
| `list` / `info <表>` / `schema` | 按需 | 表清单、含双向引用的表结构、完整 Schema |
| `get <表> [键]` | 按需 | 严格校验并输出 JSON 记录 |
| `--dryRun` | 关闭 | 预览变更，默认只清理清单内未手改的过期文件 |
| `--dataVersion <版本>` | 无 | 生成 luban.version 和管理器校验接口 |
| `-x, --xargs <k=v>` | - | 扩展选项（如 `outputCodeDir=...`、`pathValidator.rootDir=...`、`tableImporter.filePattern=...`） |
| `-v, --verbose` | `false` | 输出 Debug 级别日志 |
| `-h, --help` / `--version` | - | 完整帮助 / 版本信息 |

默认静默运行。成功时标准输出为单行 JSON，失败时标准错误返回 JSON 诊断。加 `-v` 后标准错误还包含日志。旧版独立依赖查询已合并至 `info`。迁移脚本时请按退出码选择输出流，并参考 [结果字段说明](docs/Agent使用说明文档.md#7-读取校验结果)。

---

## 从源码构建 NativeAOT 单文件

环境要求：**.NET 10 SDK** + 对应平台原生 C++ 链接器（Windows 需 Visual Studio C++ Build Tools，Linux 需 `clang` / `zlib1g-dev`，macOS 需 Xcode CLT）。

```bash
# Windows (x64) -> src/Luban/bin/Release/net10.0/win-x64/publish/ (含 luban.exe 与两份说明文档)
dotnet publish src/Luban/Luban.csproj -c Release -r win-x64

# Linux (x64) -> src/Luban/bin/Release/net10.0/linux-x64/publish/ (含 luban 与两份说明文档)
dotnet publish src/Luban/Luban.csproj -c Release -r linux-x64

# macOS (arm64) -> src/Luban/bin/Release/net10.0/osx-arm64/publish/ (含 luban 与两份说明文档)
dotnet publish src/Luban/Luban.csproj -c Release -r osx-arm64
```

---

## GitHub Actions 发布

当前仅发布 Windows x64。**Release NativeAOT** 工作流生成 `luban-win-x64.zip`，内含 `luban.exe`、`Agent使用说明文档.md` 和 `数据表配置说明文档.md`。发布前会解压核对文件、验证程序架构并运行 `luban.exe --help`。

- 推送以 `v` 开头的标签（如 `v1.0.1`）会自动发布到 GitHub Releases。
- 手动运行时，留空 `release_tag` 仅生成 Actions 构建产物。填写已有的 `v` 开头标签可重新构建并发布该标签。
- 如果 Release 已存在，只替换 `luban-win-x64.zip`，保留发布说明和其他附件。

## 致谢与许可

本项目衍生自 Code Philosophy 的开源项目 [Luban](https://github.com/focus-creative-games/luban)，遵循 [MIT License](./LICENSE)。
