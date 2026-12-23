# AGENTS.md — Luban (NativeAOT Lite) AI Agent 操作规范

本仓库产出的 `luban`（Windows 为 `luban.exe`）是**面向 AI Agent 与自动化工作流设计的精简 NativeAOT 单文件配置生成工具**。

任何 AI Agent（Codex / Claude Code / Antigravity / Cursor 等）在调用 `luban` 进行查表、建表、填表、改 Schema、校验或生成代码/数据时，**必须严格遵守本规范**。

---

## 1. 强制规范（MUST / NEVER）

### 1.1 绝对禁止（NEVER）
1. **禁止使用已移除的旧版 Luban 参数与机制**：
   - 严禁传入 `--conf`、`--customTemplateDir`、`-s`、`-p`、`-w`、`-l`（均已移除）。
   - 严禁创建或编辑 `luban.conf`、`Defines/*.xml`、`__tables__.xml`。
   - 严禁调用 `dotnet Luban.dll`、`Luban.Agent.dll`、`Luban.Mcp`（本版本为单文件原生可执行程序 `luban`）。
2. **禁止使用不支持的输入格式**：
   - 严禁将 `.json`、`.xml`、`.yaml`/`.yml`、`.lua`、`.tsv`、`.xls` 作为数据源或 Schema 输入。
   - **仅支持 `.xlsx`（OpenXML）和 UTF-8 `.csv`（固定 `,` 分隔）**。
3. **禁止将输出目录指向包含手写源码的目录**：
   - `luban` 默认会清理输出目录中不在本次生成清单内的文件（`cleanUpOutputDir=true`）。输出目录必须是专用生成目录（如 `Gen/Code`、`Gen/Data`）；若确实需要保留目录内其他文件，必须显式传 `-x outputSaver.cleanUpOutputDir=false`。
4. **禁止单次命令中多个目标共用同一输出目录**：
   - 多个 `-c` 或多个 `-d` 会并行写盘，共享目录会引发文件占用冲突。必须按目标名拆分目录（如 `-x cs-bin.outputCodeDir=... -x cs-simple-json.outputCodeDir=...`）。
5. **禁止通过削弱或删除校验器来“修通”失败**：
   - 数据校验报错时必须修正错误数据或按明确业务需求调整 Schema，严禁私自去掉 `#ref` / `#range` / `--strict`。

### 1.2 必须遵守（MUST）
1. **先查后改**：在修改或新增引用现有结构的表之前，必须先导出 `schema-json` 核实表名、字段名、类型与分组，禁止凭猜测编写。
2. **默认采用 `csv + bin` 方案**：
   - **数据源**：Agent 新建或维护配置表时，默认使用 **UTF-8（无 BOM）`.csv`**（固定 `,` 分隔）；仅当项目已有 `.xlsx` 或用户明确要求时才编辑 `.xlsx` 的目标 Sheet，且不得破坏原 `A1` 表头与无关 Sheet。
   - **导出目标**：默认使用二进制方案 **`-d bin`** 搭配对应 `*-bin` 代码目标（如 `cs-bin`、`typescript-bin`、`javascript-bin`）；仅当目标语言仅支持 JSON（如 `gdscript-json`）或用户明确要求 JSON 导出时，才使用 `-d json` / `*-json`。
3. **修改后必须闭环校验**：每次改动表结构或数据后，必须执行 `luban --dataDir <dir> -t all -f --strict --errorFormat json`，确认退出码为 `0` 后再产出代码与数据。
4. **代码与数据目标必须成对匹配**：
   - 二进制加载：`cs-bin` / `typescript-bin` / `javascript-bin` ↔ `-d bin`
   - JSON 加载：`cs-simple-json` / `cs-dotnet-json` / `cs-newtonsoft-json` / `typescript-json` / `javascript-json` / `gdscript-json` ↔ `-d json`
5. **保持字段与类名不冲突**：Bean 中不得存在 PascalCase 后与自身 Bean 类名同名的字段（例如 `Score` 表不可包含 `score` 字段，否则 C# 编译报错）。

---

## 2. 工具能力与命令速查

### 2.1 支持的全部目标

| 类别 | 可选值 |
| :--- | :--- |
| 代码目标 (`-c`) | `cs-bin`, `cs-simple-json`, `cs-dotnet-json`, `cs-newtonsoft-json`, `cs-editor-json`, `typescript-bin`, `typescript-json`, `javascript-bin`, `javascript-json`, `gdscript-json`, `schema-json` |
| 数据目标 (`-d`) | `bin`（默认 `.bin`）、`json`（默认紧凑 `.json`） |
| 内置 Target (`-t`) | `all`（默认，全分组）, `client`（`c`）, `server`（`s`）, `editor`（`e`）, 或任意自定义名配合 `-g` |
| 默认配置 | `--dataDir .`、`--topModule cfg`、`--manager Tables`、默认分组 `c,s`（`e` 为可选组） |

二进制数据默认使用 `.bin`，需要其他后缀时传入 `-x bin.fileExt=bytes` 等选项并同步调整加载路径。JSON 数据默认紧凑输出，可通过 `-x json.compact=false` 启用缩进。

### 2.2 标准 4 步工作流命令

```bash
# Step 1: 导出当前完整 Schema（只读分析，不加载数据）
luban --dataDir <dataDir> -t all -c schema-json -x outputCodeDir=<tmpSchemaDir>
# 然后读取 <tmpSchemaDir>/schema.json

# Step 2: 编写或修改 <dataDir> 下的 .csv / .xlsx

# Step 3: 严格校验（加载全部数据并运行校验器，不写业务产物，stderr 输出 JSON 诊断）
luban --dataDir <dataDir> -t all -f --strict --errorFormat json

# Step 4: 生成代码与数据（默认推荐：csv 数据源 + bin 二进制方案）
luban --dataDir <dataDir> -t client --topModule <ns> --manager Tables \
  -c cs-bin -d bin \
  -x outputCodeDir=<codeOutDir> \
  -x outputDataDir=<dataOutDir>

# Step 4 (多目标并发示例): 默认使用 *-bin + bin，按目标名分目录；仅在需要 JSON 目标时额外追加 -d json
luban --dataDir <dataDir> -t all \
  -c cs-bin -c typescript-bin -c javascript-bin \
  -d bin \
  -x cs-bin.outputCodeDir=<out>/code/cs \
  -x typescript-bin.outputCodeDir=<out>/code/ts \
  -x javascript-bin.outputCodeDir=<out>/code/js \
  -x bin.outputDataDir=<out>/data/bin
```

---

## 3. 自动收集与命名契约

工具递归扫描 `--dataDir`：

### 3.1 忽略规则
- 相对 `dataDir` 路径中，任意目录名或文件名以 `.`、`_`、`~` 开头 → **忽略**（如 `.git/`、`_bak/`、`~$Book1.xlsx`、`__tables__.csv`）。
- `.xlsx` 中 Sheet 名以 `.`、`_`、`~`、`#` 开头，或 `A1` 不以 `##` 开头 → **忽略**。

### 3.2 表名与命名空间映射
- **`.xlsx`**：文件名无需 `#` 前缀；**每个有效 Sheet 独立成一张表**（多 Sheet 不再合并为同一张表），直接以 **Sheet 名** 命名：
  - `configs.xlsx` 内 Sheet `Item` → 表 `TbItem`、Bean `Item`、数据文件 `tbitem`
  - `configs.xlsx` 内 Sheet `Item-道具表` → 表 `TbItem`（注释 `道具表`）
  - `configs.xlsx` 内 Sheet `battle.Skill` → 表 `battle.TbSkill`、Bean `battle.Skill`
  - `battle/configs.xlsx` 内 Sheet `Skill` → 表 `battle.TbSkill`（子目录自动并入命名空间）
  - Sheet 名若已为 `TbItem`，自动去重为 `TbItem`（Bean 仍为 `Item`），不会生成 `TbTbItem`。
- **`.csv`**：文件名必须匹配 `#([a-zA-Z0-9-._]+)(-.*)?$`：
  - `#Item.csv` → `TbItem`（Bean `Item`）
  - `#Item-道具表.csv` → `TbItem`（注释 `道具表`）
  - `battle/#Skill.csv` → `battle.TbSkill`（Bean `battle.Skill`）
  - 子目录名会作为命名空间，**禁止使用中文或含空格的子目录名**存放配置表。

### 3.3 可选全局 Schema 文件（自动发现）
仅当需要跨表复用的自定义 `bean`、多态继承或强类型 `enum` 时才需要创建，放置于 `<dataDir>` 或 `<dataDir>/Defines` 下自动加载：
- `__enums__.csv` / `__enums__.xlsx`
- `__beans__.csv` / `__beans__.xlsx`
- `__tables__.csv` / `__tables__.xlsx`

---

## 4. 表头与数据编写规范（直接复用模板）

### 4.1 普通键值表（`mode=map`，默认第一列为主键）
```csv
##var,id,name,price,tags
##type,int,string,int,list#sep=|,string
##group,,,s,
##,ID,名称,服务端价格,标签列表
,1001,圣剑,500,weapon|rare
,1002,护盾,300,armor
```
- A 列数据行通常留空；填 `##` 表示注释行（跳过）；填 tag（如 `dev`）可用于 `-i` / `-e` 过滤。
- 列名以 `#` 开头（如 `#备注`）表示注释列，不导出。
- 单元格含逗号 `,` 时必须使用双引号 `"` 包裹（如 `"c,s"`、`"a,b,c"`）。
- `##group` 留空表示跟随默认组（`c` 和 `s`）；填 `s` 表示仅服务端导出，客户端不可见。

### 4.2 纵表全局单例表（`mode=one`，推荐全局配置写法）
```csv
##column#mode=one,##type,##,
max_level,int,最大等级,100
init_gold,int,初始金币,500
app_title,string,应用标题,Demo
```

### 4.3 横表全局单例表（`mode=one`）
```csv
##var#mode=one,version,debug_mode
##type,int,bool
,3,true
```

### 4.4 联合索引 / 多索引列表表（`mode=list`）
```csv
##var#mode=list#index=uid+stage,uid,stage,points
##type,int,int,int
,1,1,100
,1,2,200
,2,1,150
```
- 联合唯一键：`#index=uid+stage`
- 多独立单键：`#index=uid|code` 或 `"##var#mode=list#index=uid,code"`
- 无索引纯列表：`##var#mode=list`

### 4.5 表级分组与自定义输出名
- 仅客户端：`##var#group=c,id,tip`
- 多分组（CSV 推荐用 `|` 避免与逗号冲突）：`##var#group=c|s,id,name`
- 自定义输出文件名：`##var#output=custom_items,id,name`

### 4.6 CSV 定义枚举与复用 Bean（多列组语法）
CSV 无合并单元格，多列组**必须**使用 `[开头,,,,结尾]` 且首尾名称一致（含 `*` 前缀）：
```csv
##var,full_name,comment,flags,group,tags,unique,[*items,,,,*items]
##var,,,,,,,name,alias,value,comment,tags
##,枚举全名,注释,标志位,分组,标签,唯一,名称,别名,值,注释,标签
,Quality,品质,false,,,true,COMMON,普通,1,普通,
,,,,,,,RARE,稀有,2,稀有,
```

---

## 5. 类型系统与校验器速查

### 5.1 常用类型写法（写在 `##type` 行）
- 基础类型：`bool`, `byte`, `short`, `int`, `long`, `float`, `double`, `string`, `datetime`
- 可空类型：`int?`, `string?`, `MyBean?`（**容器元素不可可空**，不能写 `list,int?`）
- 容器类型（CSV 中含逗号的类型写法须用双引号包裹，或用 `#sep=` 指定单元内分隔符）：
  - `"list,int"` / `"list#sep=|,string"`
  - `"array,int"` / `"set,string"`
  - `"map,int,string"` / `"map#sep=|,int,int"`（单元值如 `1,10|2,20` 或按表头多列/多行展开）

### 5.2 校验器写法（在 `##type` 追加 `#校验器=参数`）

| 校验器 | 写法示例 | 说明 |
| :--- | :--- | :--- |
| `ref` | `int#ref=TbItem` | 外键引用目标表主键必须存在 |
| `ref`（忽略默认值） | `int#ref=TbItem?` | 值为 0/空串时跳过引用检查 |
| `range` | `"int#range=[1,100]"` / `"float#range=(0,1]"` | 闭/开区间数值校验（CSV 含逗号需加引号） |
| `set` | `int#set=1;2;3` / `string#set=a;b` | 白名单枚举值校验 |
| `size` | `"(list#size=3),int"` / `"(list#size=[1,5]),int"` | 容器长度约束（加在容器括号上） |
| `index` | `"(list#index=pid),Part"` | 列表内元素字段唯一性并生成索引 |
| `regex` | `string#regex=^[a-z0-9_]+$` | 正则校验 |
| `not-default` | `string!` 或 `string#not-default=1` | 禁止类型默认值（0 / 空串） |
| `path` | `string#path=normal;*.png` | 资源文件存在校验（需传 `-x pathValidator.rootDir=<dir>`） |

---

## 6. 生成代码运行时加载范式

| 目标 | 加载示例 |
| :--- | :--- |
| **C# (`cs-bin`)** | `var tables = new cfg.Tables(f => new Luban.ByteBuf(File.ReadAllBytes($"{dir}/{f}.bin")));` |
| **C# (`cs-simple-json`)** | `var tables = new cfg.Tables(f => Luban.SimpleJSON.JSON.Parse(File.ReadAllText($"{dir}/{f}.json")));` |
| **C# (`cs-dotnet-json`)** | `var tables = new cfg.Tables(f => JsonDocument.Parse(File.ReadAllText($"{dir}/{f}.json")).RootElement);` |
| **TypeScript (`typescript-bin`)** | `const tables = new Tables(f => new ByteBuf(fs.readFileSync(`${dir}/${f}.bin`)));` |
| **TypeScript / JS (`*-json`)** | `const tables = new Tables(f => JSON.parse(fs.readFileSync(`${dir}/${f}.json`, 'utf8')));` |
| **GDScript (`gdscript-json`)** | `var tables = Schema.CfgTables.new(func(f): return JSON.parse_string(FileAccess.get_file_as_string("%s/%s.json" % [dir, f])))` |

---

## 7. 结构化错误诊断与自动修复协议

执行带 `--errorFormat json` 的命令失败（退出码 `1`）时，从 `stderr` 末尾解析 JSON：

```json
{
  "version": 1,
  "ok": false,
  "exitCode": 1,
  "errors": [
    {
      "category": "data | schema | validation | codegen | cli | runtime",
      "code": "error.xxx",
      "message": "错误详情",
      "file": "触发错误的文件路径",
      "location": "Sheet 或单元格位置",
      "fieldPath": "出错字段路径"
    }
  ]
}
```

### 常见错误速查与自动修复动作

| 错误关键词 | 原因 | 修复动作 |
| :--- | :--- | :--- |
| `is not valid UTF-8` / `uses encoding 'utf-16'` | CSV 编码不是 UTF-8 | 以 UTF-8（无 BOM）重新保存该 CSV |
| `Unsupported data file format` / `找不到 schema loader` | 使用了非 `.xlsx`/`.csv` 格式 | 转换为 `.xlsx` 或 UTF-8 `.csv` |
| `不包含有效的工作表` | `A1` 未以 `##` 开头 | 检查并补全 `A1` 为 `##var` / `##column` |
| `生成的 c# 字段名与类型名相同` | Bean 字段与类名同名 | 重命名字段或表名 |
| `table mode=one, but size != 1` | 单例表数据行不是 1 条 | 确保有效数据行恰好为 1 条 |
| `默认索引 id 不能导出` | 主键列被当前 `-t` 分组过滤 | 主键列 `##group` 留空或包含该目标分组 |
| `being used by another process` | 多目标并发写入同一目录 | 改为 `-x <target>.outputCodeDir=...` 分目录 |
| `Unknown option` | 使用了已删除的旧参数（`--conf`/`-s`/`-p`/`-w`） | 按本规范第 2 节替换为新参数 |
