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

- **运行时加载**：默认全量加载。构造管理器时传入第二个参数 `true` 可启用懒加载，支持按表预加载、查询缓存、卸载与重载。详见 [Agent 使用说明第 6 节](./docs/Agent使用说明文档.md#6-加载生成的数据)。

- **极小单文件 NativeAOT**：全静态编译、零反射、无外部 DLL/模板依赖（Windows `win-x64` 单个 `luban.exe` 约 **6.96 MB**），第三方 NuGet 依赖仅保留 `ExcelDataReader`。
- **命令行配置**：内置默认分组与目标（`all` / `client` / `server` / `editor`），所有配置均可通过默认值 + 命令行参数控制。
- **表头自描述，免维护 `__tables__`**：
  - `.xlsx`：自动按工作表（Sheet）独立成表，直接使用 Sheet 名作为表名。
  - `.csv`：支持 `#表名[-注释].csv` 自动导入，强制 **UTF-8** 编码校验，彻底杜绝 GBK/ANSI 乱码隐患。
  - 支持在 A1 单元格直接声明 `#mode=one|list|map`、`#index=...`、`#group=...`、`#output=...`。
- **聚焦常用目标**：内置 C#、TypeScript、JavaScript、GDScript 纯 C# 代码生成器与 `bin` / `json` 导出，完整保留全部数据校验器与 `schema-json` / `--errorFormat json` 机器可读诊断。

---

## 支持范围

| 类别 | 内置支持 |
| :--- | :--- |
| **代码生成 (`-c`)** | `cs-bin`, `cs-simple-json`, `cs-dotnet-json`, `cs-newtonsoft-json`, `cs-editor-json`, `typescript-bin`, `typescript-json`, `javascript-bin`, `javascript-json`, `gdscript-json`, `schema-json` |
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
当项目需要跨表复用的自定义 `bean`、多态继承或强类型 `enum` 时，可在 `<dataDir>` 或 `<dataDir>/Defines` 下放置 `__enums__.xlsx/.csv`、`__beans__.xlsx/.csv`、`__tables__.xlsx/.csv`，工具会自动发现加载（也可通过 `--enumSchema` / `--beanSchema` / `--tableSchema` 显式指定）。

---

## 快速上手

### 数据导出选项

- `-d bin` 默认生成 `.bin`。原项目使用 `.bytes` 时追加 `-x bin.fileExt=bytes`，自定义后缀也可带前导点。加载代码中的文件后缀应与导出设置一致。
- `-d json` 默认生成紧凑的 `.json` 数组。追加 `-x json.compact=false` 可启用换行和缩进。

### 基本用法

```bash
# 导出 Data 目录中的配置表为 C# + 二进制
luban --dataDir ./Data -c cs-bin -d bin -x outputCodeDir=gen/cs -x outputDataDir=gen/bin

# 指定客户端目标、自定义命名空间与管理类
luban --dataDir ./Data -t client --topModule mygame --manager GameTables \
  -c cs-bin -d bin \
  -x outputCodeDir=gen/cs -x outputDataDir=gen/bin

# 多语言 + 多格式并发导出（多目标时请按目标名区分输出目录）
luban --dataDir ./Data -t all \
  -c cs-bin -c typescript-bin -c javascript-json -c gdscript-json \
  -d bin -d json \
  -x cs-bin.outputCodeDir=out/cs \
  -x typescript-bin.outputCodeDir=out/ts \
  -x javascript-json.outputCodeDir=out/js \
  -x gdscript-json.outputCodeDir=out/gd \
  -x bin.outputDataDir=out/bin \
  -x json.outputDataDir=out/json

# 仅执行严格校验并输出 JSON 诊断报告（CI / Agent 推荐）
luban --dataDir ./Data -f --strict --errorFormat json
```

### 命令行参数一览

| 参数 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `--dataDir <dir>` | `.` | 数据源根目录 |
| `-t, --target <name>` | `all` | 导出目标：`all` / `client`(`c`) / `server`(`s`) / `editor`(`e`) 或自定义名 |
| `--topModule <ns>` | `cfg` | 顶级命名空间（传 `""` 为无命名空间） |
| `--manager <name>` | `Tables` | 根表管理类名 |
| `-g, --group <g1,g2>` | 按 target 映射 | 覆盖当前目标导出的分组 |
| `--defineGroup <specs>` | `c,s,e:optional` | 自定义可用分组（`:optional` 表示非默认组） |
| `--tableSchema <files>` | 自动发现 | 显式指定表定义 `.xlsx`/`.csv` |
| `--beanSchema <files>` | 自动发现 | 显式指定 Bean 定义 `.xlsx`/`.csv` |
| `--enumSchema <files>` | 自动发现 | 显式指定枚举定义 `.xlsx`/`.csv` |
| `-c, --codeTarget <names>` | - | 代码生成目标（可重复传入） |
| `-d, --dataTarget <names>` | - | 数据导出目标（可重复传入） |
| `-f, --forceLoadTableDatas` | `false` | 无 `-d` 时强制加载数据并执行校验 |
| `-i, --includeTag <tags>` | - | 仅导出包含指定标签的记录 |
| `-e, --excludeTag <tags>` | - | 排除包含指定标签的记录 |
| `--variant <k=v>` | - | 字段/表变体设置 |
| `-o, --outputTable <names>` | - | 仅导出指定表 |
| `--timeZone <tz>` | 系统默认 | `datetime` 时区（如 `Asia/Shanghai`） |
| `--strict` | `false` | 数据校验失败时返回非 0 退出码 |
| `--locale <en\|zh>` | 系统语言 | 错误/警告消息语言 |
| `--errorFormat <text\|json>` | `text` | 错误输出格式（`json` 面向 CI / AI Agent） |
| `-x, --xargs <k=v>` | - | 扩展选项（如 `outputCodeDir=...`、`pathValidator.rootDir=...`、`tableImporter.filePattern=...`） |
| `-v, --verbose` | `false` | 输出 Debug 级别日志 |
| `-h, --help` / `--version` | - | 查看帮助 / 版本信息 |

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

在 Actions 中手动运行 **Release NativeAOT** 可验证构建并下载产物。推送以 `v` 开头的 Git 标签（例如 `v5.2.1`）时，Windows x64 和 macOS ARM64 分别在原生 Runner 上并行编译。两个压缩包解压后都通过启动测试，且 Linux 汇总任务核对程序架构后，工作流才会创建对应标签的 GitHub Release。

| 压缩包 | 可执行文件 |
| --- | --- |
| `luban-win-x64.zip` | `luban.exe` |
| `luban-osx-arm64.zip` | `luban` |

每个压缩包根目录还包含 `Agent使用说明文档.md` 和 `数据表配置说明文档.md`。手动运行默认只上传构建产物。填写已有的 `v` 开头标签可为该标签补发 Release。若 Release 已存在，工作流会替换两个同名压缩包，保留发布说明和其他附件。ARM64 Runner 不可用时，勾选 `intel_mac` 可由 Intel Mac 交叉编译 ARM64 程序，此时用架构和签名检查代替 macOS 启动测试。

## 致谢与许可

本项目衍生自 Code Philosophy 的开源项目 [Luban](https://github.com/focus-creative-games/luban)，遵循 [MIT License](./LICENSE)。
