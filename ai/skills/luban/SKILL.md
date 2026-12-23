---
name: luban
description: Use the slim NativeAOT single-file `luban` CLI (no luban.conf, xlsx + UTF-8 csv only, C#/TypeScript/JavaScript/GDScript, bin/json) to inspect schemas, add/edit config tables, validate data with strict JSON diagnostics, and generate code/data. Use whenever working with game config tables (.xlsx/.csv), Luban schema/validators, or generated config code/data.
---

# Luban (NativeAOT Lite) Agent Skill

本 Skill 用于指导 AI Agent 正确使用精简版 NativeAOT 单文件 **`luban`**（Windows 为 `luban.exe`）。

## 硬性约束（绝不可违反）

- **无 `luban.conf` / 无 XML Schema**：不要创建或传递 `--conf`、`Defines/*.xml`、`--customTemplateDir`、`-s`、`-p`、`-w`、`-l`。
- **仅支持 `.xlsx` 和 UTF-8 `.csv`**：不要创建 `.json` / `.xml` / `.yaml` / `.lua` / `.tsv` / `.xls` 作为数据源或 Schema；`.csv` 强制 UTF-8 且固定 `,` 分隔。
- **Agent 优先使用 UTF-8 无 BOM `.csv`**：新建或批量编辑表优先写 `.csv`；编辑已有 `.xlsx` 时只改目标 Sheet，不动 `A1` 元信息和无关 Sheet。
- **不要指向手写源码目录输出**：默认会清理输出目录中的非生成文件；必须输出到专用目录（或显式加 `-x outputSaver.cleanUpOutputDir=false`）。
- **多目标必须分目录**：同一次命令传多个 `-c` 或多个 `-d` 时，必须用 `-x <target>.outputCodeDir=...` / `-x <target>.outputDataDir=...` 分开目录，防止并发写盘锁冲突。
- **禁止削弱校验修数据**：遇到校验失败必须修数据或按需求调整 Schema，禁止私自删掉 `#ref` / `#range` / `--strict`。

## 收集与命名规则

递归扫描 `--dataDir`（默认 `.`）：
- **忽略**：路径中任意目录/文件名以 `.`、`_`、`~` 开头；`.xlsx` 中 Sheet 名以 `.`、`_`、`~`、`#` 开头或 `A1` 不以 `##` 开头。
- **`.xlsx`**：文件名无需 `#` 前缀；**每个有效 Sheet 独立成一张表**（不再合并多 Sheet），直接以 Sheet 名命名（如 `Item` → `TbItem`、`Item-道具` → `TbItem`、`battle.Skill` → `battle.TbSkill`；已有 `Tb` 前缀自动去重）。
- **`.csv`**：文件名须匹配 `#([a-zA-Z0-9-._]+)(-.*)?$`（如 `#Item.csv`、`battle/#Skill.csv`）。
- **子目录**自动拼入命名空间（子目录名须为合法英文标识符）。
- **可选全局 Schema**（自动发现于 `<dataDir>` 或 `<dataDir>/Defines`）：`__enums__.csv/.xlsx`、`__beans__.csv/.xlsx`、`__tables__.csv/.xlsx`。

## 常用表头模板

### 1. 普通键值表（`#Item.csv` 或 `.xlsx` 中 `Item` Sheet）
```csv
##var,id,name,price,tags
##type,int,string,int,list#sep=|,string
##group,,,s,
##,ID,名称,服务端价格,标签
,1001,圣剑,500,weapon|rare
```

### 2. 纵表单例表（`#Global.csv` 或 `Global` Sheet）
```csv
##column#mode=one,##type,##,
max_level,int,最大等级,100
init_gold,int,初始金币,500
```

### 3. 横表单例 / 联合索引列表 / 表级分组
- 横表单例：`##var#mode=one,version,debug_mode`
- 联合索引列表：`##var#mode=list#index=uid+stage,uid,stage,points`
- 表级分组：`##var#group=c` 或 `##var#group=c|s`
- 自定义输出名：`##var#output=my_items`

### 4. CSV 校验器写法（含逗号须双引号包裹）
- 引用：`int#ref=TbItem`（忽略 0：`int#ref=TbItem?`）
- 范围：`"int#range=[1,100]"`
- 白名单：`int#set=1;2;3`
- 集合长度：`"(list#size=[1,5]),int"`
- 列表索引：`"(list#index=pid),Part"`
- 非默认：`string!` / 正则：`string#regex=^[a-z0-9_]+$` / 资源路径：`string#path=normal;*.png`（需 `-x pathValidator.rootDir=<dir>`）

## 标准 4 步执行闭环

```bash
# 1. 先导出并读取 schema.json，确认现有表/字段/分组
luban --dataDir <dataDir> -t all -c schema-json -x outputCodeDir=<tmpDir>

# 2. 按规范新增或修改 .csv / .xlsx（注意 Bean 字段名不可与类名同名）

# 3. 严格校验（不生成业务产物，失败时从 stderr 末尾解析 JSON 诊断并修复重跑）
luban --dataDir <dataDir> -t all -f --strict --errorFormat json

# 4. 生成目标代码与数据
luban --dataDir <dataDir> -t client --topModule cfg --manager Tables \
  -c cs-bin -d bin \
  -x outputCodeDir=<codeDir> \
  -x outputDataDir=<dataOutDir>
```

## 内置目标速查

- `-c`：`cs-bin`, `cs-simple-json`, `cs-dotnet-json`, `cs-newtonsoft-json`, `cs-editor-json`, `typescript-bin`, `typescript-json`, `javascript-bin`, `javascript-json`, `gdscript-json`, `schema-json`
- `-d`：`bin`, `bin-offset`, `json`, `json2`, `json-convert`
- `-t`：`all`（默认）, `client`(`c`), `server`(`s`), `editor`(`e`)，可用 `-g` 覆盖分组
