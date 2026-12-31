# Luban 兼容性与回归测试

工具实现位于 [go/](../go/README.md)，仅引入 `github.com/xuri/excelize/v2` 一项外部直接依赖（正则使用 Go 标准库 `regexp` / RE2）。测试运行命令见[测试说明](README.md)。

## 验证范围

| 范围 | Go 实现及验收依据 |
| --- | --- |
| 参数与查询 | `main.go`、`options.go`、`query.go`、`export.go`。覆盖默认目录、无参校验、短命令、原始 UTF-8 输出、已移除选项与目标的拒绝、多目标与代码单独输出、非法组合和内置分组 |
| 文件发现与元数据 | `schema.go`、`inputs.go`。覆盖 UTF-8 CSV（含 BOM/CRLF、只读 `--checkExcel` 聚合诊断、`format` 值保持与幂等、CSV 越界列保护与兼容冒号格式）、多 Sheet XLSX、`##global` 全局纵表、分组、子目录与 A1 白名单标签，并拒绝已移除的元定义文件 |
| 类型与校验 | `types.go`、`values.go`、`validators.go`、`dates.go`。测试整数边界（仅十进制 `int`/`long`）、严格布尔（`true`/`false`，留空默认 `false`）、统一可空语义（所有 `?` 类型留空或 `null` 均为空值）、日期与时间格式、内置 `vec2`/`vec3`（默认 `;`）、泛型容器（`list<T>`/`set<T>`/`map<K:V>`，默认 `\|`、键值 `=`，含嵌套分隔符冲突校验）、`#range=[a..b]`、`#set=a\|b`、Go RE2 正则、`#kvsep`、`ref<Item>` 类型推断、单目标与列表索引外键引用、数据行 A 列校验（空白或 `#` 注释行）及错误定位 |
| Bin | `export.go`。覆盖变长整数、UTF-8、浮点、向量与集合，用内嵌的纯托管 C#/TS/JS/GD `ByteBuf` 读取验证 |
| 生成代码 | `code.go`、`csharp.go`、`godot.go`、`templates/`。覆盖四个单文件目标（`Schema.cs` / `schema.ts` / `schema.js` / `schema.gd`，统一 UTF-8 + LF、支持 `outputFile`）、C# `.NET`/`Unity` 向量切换、TS `string#set` 联合类型及保留字校验；四门语言均保留原始外键值（无 `*_Ref`/`ResolveRef`），按表独立懒加载与卸载，JS/TS 支持异步加载 |
| 输出与增量 | `output.go`。验证空跑、重叠路径、过期清理、编辑保护、变更前复查、按表及可见列计算签名的增量复用和用户缓存清单自愈 |
| 构建与发布 | `scripts/package.py` 与 `release.yml` 在 Linux 一次交叉编译 5 平台，同时产出 `luban.zip` 与 npm 包，Windows 解压 `luban.zip` 并运行回归测试 |

## 测试证据

- **Go 原生单测与契约测试**（`go/main_test.go`、`go/contract_test.go`）：覆盖 70+ 项字段解析与校验边界、Go RE2 正则、原始 UTF-8 查询输出、嵌套容器、分组/外键引用、紧凑整数、固定 UTC+8、`vec2`/`vec3` 解析与编码、C# 单文件 `Schema.cs`（`.NET`/`Unity` 向量与 `-x cs.outputFile`）、TS `string#set` 联合类型、用户缓存清单、跨机覆盖、损坏/切目标清单自愈、LF 统一换行以及所有已移除选项与语法拒绝。
- **二进制与 Excel 回归**（[go/regression.py](../go/regression.py)）：验证 Excel 公式缓存、12 种 Excel 日期与数字格式（含 1904 纪元）、手册 CSV 全目标生成，并自动执行 [Agent 命令检查](../go/agent_checks.py)（批量查询、精确过滤、分页、反向引用、循环依赖、无关表隔离、50 条诊断上限、目录保护等）。
- **下游联测**（[lazy_tables.py](scripts/lazy_tables.py) 与 [generated_api.py](scripts/generated_api.py)）：编译并运行 C#（含 `.NET` 与 `Unity` 向量模式）、TypeScript、JavaScript 与 GDScript 消费端。

## 面向 Agent 的精简与已移除项

为降低 Agent 上下文消耗与误用风险，以下历史特性已明确移除，调用时返回结构化错误且不写盘：

- **元定义表**：`__tables__`、`__beans__`、`__enums__`（全部表由文件名/工作表自动导入，固定 `Tb{0}` / `T{0}` 命名；内置 `vec2`/`vec3` 覆盖常见结构；枚举值约束使用 `string#set` / `int#set` 或外键表；多字段明细用扁平 `mode=list` 子表）。
- **多列/跨行嵌套语法与重型特性**：`[group, group]` 多列组、`[*items, *items]` 跨行列表、`#index` 列表 Bean 索引、多态继承 Bean（`parent`/`abstract`/`typeID`）、Excel 合并列 Map、旧纵表标记 `##column`/`##var#column`、A1 的 `#mode=...`（统一改用 `##var` / `##list` / `##global`）、横表单例、`#output=...`（统一按表名推导输出名）、`array` 容器类型（统一使用 `list`）、行内元数据（`&comment=`/`&tags=`）、多目标 `#ref=TbA,TbB`、单例 Map 字段 `#ref=field@TbGlobal`，以及代码侧 `*_Ref`/`ResolveRef` 与级联卸载（`#ref` 保留用于校验、`info` 与 `refs` 查询）。
- **JSON 导出目标**：`json` 数据目标与 `*-json`、`schema-json` 代码目标（查结构统一用 `luban schema`，查数据用 `luban get`）。
- **冗余 CLI 与 `-x` 选项**：`-v`/`--verbose`、`-i`/`--includeTag`、`-e`/`--excludeTag`（数据行 A 列仅允许留空或 `#` 注释行）、`-g`/`--group` 与 `editor`（`e`）分组（仅保留内置 `c`/`s`）、`-o`/`--outputTable`、`--defineGroup`、`--dataVersion`（及 `luban.version`）、`--variant`、`fileEncoding`、`lineEnding`（统一 LF）、`dataExporter=null`、`outputSaver=null`、`outputSaver.*` 前缀别名、`tableImporter.*` 前缀、`tableNameFormat`/`valueTypeNameFormat`/`filePattern`/`sheetPattern`/`tableNamespaceFormat`、`pathValidator.rootDir` 与 `#path` 校验器、`--timeZone`（固定 UTC+8）。
- **旧版逗号容器/校验器与精简语法**：旧版 `list,int` / `(list#sep=|),int` / `int#range=[1,9]` / `string#set=A,B` 已替换为全表免引号规范（`list<int>` / `set<T>` / `map<K:V>`、`vec2`/`vec3` 默认 `;`、`#range=[1..9]`、`#set=A|B`）；A1 `#index`/`#group` 及 `##group` 多值仅支持 `|`；整数仅保留十进制 `int`/`long`（移除 `byte`/`short` 与 `0x` 十六进制）；表头行仅允许 `##var`/`##list`/`##global`、`##type`、`##group` 与精确 `##` 注释行；CSV 文件名不再强制 `#` 前缀（兼容旧 `#` 文件名）。

## 已知边界和未覆盖范围

- `get` 和 `refs` 按依赖范围读取数据。普通横表先读表头，选中的表再读取记录；`##global` 纵表读取完整内容。
- 时间字段按 UTC+8 解析。Unix 秒数可使用 `long`。
- 正则引擎使用 Go 标准库 `regexp`（RE2 线性时间，无回溯风险，不支持前后断言与回溯引用），按 Unicode 字符匹配。读取 Excel 缓存值时不会重新计算公式。
- 现有结果仅证明所测契约，不能据此保证所有未覆盖的自定义布局或业务工程完全一致。
