# Luban Agent 使用说明

完整配表示例见 [数据表配置说明](./数据表配置说明文档.md)，包括跨表引用、嵌套 Bean、列表、多态和配置变体。

Luban 从 UTF-8 CSV 和 Excel 工作簿（`.xlsx`）读取表结构与数据，可导出 Schema、校验数据、生成代码和数据文件。新建表默认采用 UTF-8 CSV（无 BOM）和二进制导出。

## 1. 从配置表生成代码和数据

以下命令在项目根目录执行，假设 `luban` 已加入 PATH。在 Windows PowerShell 中使用当前目录的程序时，将命令开头的 `luban` 换成 `.\luban.exe`。运行 `luban --help` 查看命令行参数。

**准备数据。** 新项目可将第 4.1 节的示例保存为 `Data/#Item.csv`。维护已有项目时，先运行以下命令，读取 `Gen/Schema/schema.json` 核对表名、字段、类型和分组，再修改对应的 CSV 或工作表。

```bash
luban --dataDir Data -t all -c schema-json -x outputCodeDir=Gen/Schema
```

**校验所有分组。** `-f` 加载表数据，`--strict` 将校验失败视为错误。退出码为 0 后再执行生成命令。

```bash
luban --dataDir Data -t all -f --strict --errorFormat json
```

**生成客户端 C# 代码和二进制数据。** 下例使用默认命名空间 `cfg` 和管理类 `Tables`。示例表会生成 `Gen/Code/Item.cs`、`Gen/Code/TbItem.cs` 和 `Gen/Data/tbitem.bin` 等文件。

```bash
luban --dataDir Data -t client -c cs-bin -d bin -x outputCodeDir=Gen/Code -x outputDataDir=Gen/Data
```

**输出目录会自动清理。** 每个目标使用独立的生成目录，包括 Schema 目录。保留目录内其他文件时，追加 `-x outputSaver.cleanUpOutputDir=false`。

## 2. 选择生成目标

| 用途 | 代码目标 `-c` | 数据目标 `-d` |
| --- | --- | --- |
| 二进制加载 | `cs-bin`、`typescript-bin`、`javascript-bin` | `bin` |
| JSON 加载 | `cs-simple-json`、`cs-dotnet-json`、`cs-newtonsoft-json`、`typescript-json`、`javascript-json`、`gdscript-json` | `json` |
| 查看表结构 | `schema-json` | 省略 |

**数据文件的后缀和排版**

- `-d bin` 默认使用 `.bin`。例如 `TbItem` 输出为 `tbitem.bin`。指定 `-x bin.fileExt=bytes` 或 `-x bin.fileExt=.bytes` 可生成 `tbitem.bytes`。后缀不会改变二进制编码。第 6 节加载函数收到的文件名不含后缀，请按实际设置拼接。
- `-d json` 默认使用紧凑排版，例如 `[{"id":1,"name":"木剑"}]`。指定 `-x json.compact=false` 可生成带缩进的 JSON。此选项仅影响表数据。

```bash
luban --dataDir Data -t all -c cs-bin -d bin -x bin.fileExt=bytes -x outputCodeDir=Gen/Bytes/Code -x outputDataDir=Gen/Bytes/Data
luban --dataDir Data -t all -c gdscript-json -d json -x json.compact=false -x outputCodeDir=Gen/Gd/Code -x outputDataDir=Gen/Gd/Data
```

还可选择代码目标 `cs-editor-json`。用 `--topModule` 设置命名空间，用 `--manager` 设置管理类名。

`-t` 可选 `all`、`client`（c）、`server`（s）、`editor`（e）。使用 `-g` 指定分组，例如 `-t custom -g c,s`。

一次生成多种语言时，重复传入 `-c`，并为每种语言指定输出目录。以下示例共用一份二进制数据。

```bash
luban --dataDir Data -t all -c cs-bin -c typescript-bin -c javascript-bin -d bin -x cs-bin.outputCodeDir=out/cs -x typescript-bin.outputCodeDir=out/ts -x javascript-bin.outputCodeDir=out/js -x bin.outputDataDir=out/bin
```

## 3. 扫描目录与表命名

工具递归扫描 `--dataDir`：

### 3.1 忽略规则
- 相对 `dataDir` 路径中，任意目录名或文件名以 `.`、`_`、`~` 开头 → **忽略**（如 `.git/`、`_bak/`、`~$Book1.xlsx`、`__tables__.csv`）。
- `.xlsx` 中 Sheet 名以 `.`、`_`、`~`、`#` 开头，或 `A1` 不以 `##` 开头 → **忽略**。

### 3.2 表名与命名空间映射
- **`.xlsx`**：文件名无需 `#` 前缀；**每个有效 Sheet 独立成一张表**，直接以 **Sheet 名** 命名：
  - `configs.xlsx` 内 Sheet `Item` → 表 `TbItem`、Bean `Item`、数据文件 `tbitem`
  - `configs.xlsx` 内 Sheet `Item-道具表` → 表 `TbItem`（注释 `道具表`）
  - `configs.xlsx` 内 Sheet `battle.Skill` → 表 `battle.TbSkill`、Bean `battle.Skill`
  - `battle/configs.xlsx` 内 Sheet `Skill` → 表 `battle.TbSkill`（子目录自动并入命名空间）
  - Sheet 名若已为 `TbItem`，自动去重为 `TbItem`（Bean 仍为 `Item`），不会生成 `TbTbItem`。
- **`.csv`**：文件名必须匹配 `#([a-zA-Z0-9-._]+)(-.*)?$`：
  - `#Item.csv` → `TbItem`（Bean `Item`）
  - `#Item-道具表.csv` → `TbItem`（注释 `道具表`）
  - `battle/#Skill.csv` → `battle.TbSkill`（Bean `battle.Skill`）
  - 子目录名会作为命名空间，建议使用英文标识符命名。

### 3.3 可选全局 Schema 文件（自动发现）
仅当需要跨表复用的自定义 `bean`、多态继承或强类型 `enum` 时才需要创建，放置于 `<dataDir>` 或 `<dataDir>/Defines` 下自动加载：
- `__enums__.csv` / `__enums__.xlsx`
- `__beans__.csv` / `__beans__.xlsx`
- `__tables__.csv` / `__tables__.xlsx`

---

## 4. CSV 表头和数据示例

### 4.1 普通键值表（`mode=map`，默认第一列为主键）
```csv
##var,id,name,price,tags
##type,int,string,int,"(list#sep=|),string"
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
- 多独立单键：`"##var#mode=list#index=uid,code"`
- 无索引纯列表：`##var#mode=list`

### 4.5 表级分组与自定义输出名
- 仅客户端：`##var#group=c,id,tip`
- 多分组（CSV 推荐用 `|` 避免与逗号冲突）：`##var#group=c|s,id,name`
- 自定义输出文件名：`##var#output=custom_items,id,name`

### 4.6 在 `__enums__.csv` 中定义枚举
多列组使用 `[开头,,,,结尾]` 且首尾名称一致（含 `*` 前缀）：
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
- 可空类型：`int?`, `string?`, `MyBean?`
- 容器类型（CSV 中含逗号的类型写法须用双引号包裹，用 `#sep=` 指定单元内分隔符）：
  - `"list,int"` / `"(list#sep=|),string"`
  - `"array,int"` / `"set,string"`
  - `"map,int,string"` / `"(map#sep=|),int,int"`

### 5.2 校验器写法（在 `##type` 追加 `#校验器=参数`）

| 校验器 | 写法示例 | 说明 |
| :--- | :--- | :--- |
| `ref` | `int#ref=TbItem` | 外键引用目标表主键必须存在 |
| `ref`（忽略默认值） | `int#ref=TbItem?` | 值为 0/空串时跳过引用检查 |
| `range` | `"int#range=[1,100]"` / `"float#range=(0,1]"` | 闭/开区间数值校验（CSV 含逗号需加引号） |
| `set` | `"int#set=1,2,3"` / `"string#set=a,b"` | 白名单枚举值校验 |
| `size` | `"(list#size=3),int"` / `"(list#size=[1,5]),int"` | 容器长度约束（加在容器括号上） |
| `index` | `"(list#index=pid),Part"` | 列表内元素字段唯一性并生成索引 |
| `regex` | `string#regex=^[a-z0-9_]+$` | 正则校验 |
| `not-default` | `string!` 或 `string#not-default=1` | 禁止类型默认值（0 / 空串） |
| `path` | `string#path=normal;*.png` | 资源文件存在校验（需传 `-x pathValidator.rootDir=<dir>`） |

---

## 6. 加载生成的数据

### 6.1 默认全量加载

管理器只接收加载函数时，构造阶段会读取本次导出的全部表。以下示例沿用这个行为。

| 目标 | 加载示例 |
| :--- | :--- |
| **C# (`cs-bin`)** | `var tables = new cfg.Tables(f => new Luban.ByteBuf(File.ReadAllBytes($"{dir}/{f}.bin")));` |
| **C# (`cs-simple-json`)** | `var tables = new cfg.Tables(f => Luban.SimpleJSON.JSON.Parse(File.ReadAllText($"{dir}/{f}.json")));` |
| **C# (`cs-dotnet-json`)** | `var tables = new cfg.Tables(f => JsonDocument.Parse(File.ReadAllText($"{dir}/{f}.json")).RootElement);` |
| **TypeScript / JS (`*-bin`)** | `const tables = new Tables(f => new ByteBuf(loadBytes(f)));` |
| **TypeScript / JS (`*-json`)** | `const tables = new Tables(f => JSON.parse(fs.readFileSync(dir + '/' + f + '.json', 'utf8')));` |
| **GDScript (`gdscript-json`)** | `var tables = Schema.CfgTables.new(func(f): return JSON.parse_string(FileAccess.get_file_as_string("%s/%s.json" % [dir, f])))` |

---

### 6.2 按需加载与卸载

用新版工具重新生成代码即可使用下列接口。数据表格式和命令行参数保持不变。给构造函数传入第二个参数 `true` 后，首次访问表属性时才调用同步加载函数，此后复用缓存。两种模式都支持卸载。

以下示例使用 [配表手册](./数据表配置说明文档.md) 中的物品表和商店表。管理接口接收表名 `TbItem`，加载函数接收输出文件名 `tbitem`（不含扩展名）。设置 `#output=goods` 后，传给加载函数的名称变为 `goods`。

**C#**

```csharp
var tables = new cfg.Tables(
    file => new Luban.ByteBuf(File.ReadAllBytes($"{dir}/{file}.bin")),
    lazy: true);
var item = tables.TbItem.Get(1001);       // 首次读取物品表
tables.Load(nameof(cfg.Tables.TbShop));   // 提前加载商店表
bool loaded = tables.IsLoaded("TbItem"); // 仅查询，不触发读取
tables.Unload("TbItem");                 // 同时移除引用物品的商店表缓存
var fresh = tables.TbItem.Get(1001);     // 再次读取
tables.LoadAll();                        // 补齐未加载的表
tables.UnloadAll();                      // 清空管理器缓存
```

**TypeScript / JavaScript**

```ts
import { ByteBuf, Tables } from './schema'

// loadBytes 由项目提供，同步返回 ArrayBuffer 或 Uint8Array。
const tables = new Tables(file => new ByteBuf(loadBytes(file)), true)
const shop = tables.TbShop.get(1)
tables.isLoaded('TbItem')
tables.unload('TbItem')
tables.load('TbShop')
tables.loadAll()
tables.unloadAll()
```

**GDScript**

```gdscript
var loader = func(file): return JSON.parse_string(FileAccess.get_file_as_string("%s/%s.json" % [dir, file]))
var tables = Schema.CfgTables.new(loader, true)
var item = tables.tbItem.get_item(1001)
tables.load_table("TbShop")
tables.is_loaded("TbItem")
tables.unload("TbItem")
tables.load_all()
tables.unload_all()
```

### 6.3 小游戏中的 JS 和 TS 二进制加载

`typescript-bin` 和 `javascript-bin` 会把 `ByteBuf` 写进生成的模块。升级后重新生成代码，从同一个模块导入 `ByteBuf` 与 `Tables`。使用原生 ES 模块的 JS 项目可写 `import { ByteBuf, Tables } from './schema.js'`。

如果平台通过异步接口获取资源，可以先把所需的二进制文件及其依赖放入缓存，再同步读表。以下示例对应默认文件名 `tbitem.bin`。

```js
import { ByteBuf, Tables } from './schema.js'

export function createTables(files) {
    // files 为 Map，键为文件名，值为原始二进制数据。
    return new Tables(name => {
        const bytes = files.get(name + '.bin')
        if (!bytes) throw new Error('配置尚未就绪 ' + name)
        return new ByteBuf(bytes)
    }, true)
}
```

每次加载都用原始数据创建新读取器，避免复用已读到末尾的游标。传入 `Uint8Array` 子视图时直接传视图本身，以保留偏移和长度。内置解码支持中文和 Emoji，无需 `TextDecoder`、DOM 或 Node.js 的 `Buffer`。长整数沿用 JS 的 `number`，精确整数范围为 ±(2⁵³ − 1)，超出范围且要求精确的编号建议使用字符串。

### 6.4 引用与缓存生命周期

- C#、TypeScript 和 JavaScript 在解析生成的对象引用时自动加载依赖。循环引用复用同一批表实例。如果加载函数抛出异常，本次新增的缓存会回滚，修复后可重试。
- 卸载物品表会同时移除直接或间接持有其对象引用的表。单独卸载商店表时，物品表仍可复用。GDScript 记录保留外键值，按需分别加载和卸载各表。
- 单表卸载返回布尔值，未缓存时返回 `false`。清空缓存后可以继续使用原管理器。
- 卸载只移除管理器持有的引用。业务代码保存的旧记录仍然有效，重载后请重新查询。加载函数应在每次调用时提供可从头读取的数据，外部资源缓存由调用方管理。

## 7. 读取校验结果

使用 `--errorFormat json` 时，从标准错误流中读取 JSON 诊断。退出码为 1 时，遍历 `errors`，按 `file`、`location` 和 `fieldPath` 定位报错，结合 `message` 修正数据后重新执行第 1 节的严格校验。

| 错误关键词 | 原因 | 修复动作 |
| :--- | :--- | :--- |
| `is not valid UTF-8` / `uses encoding 'utf-16'` | CSV 编码不是 UTF-8 | 以 UTF-8（无 BOM）重新保存该 CSV |
| `不包含有效的工作表` | `A1` 未以 `##` 开头 | 检查并补全 `A1` 为 `##var` / `##column` |
| `生成的 c# 字段名与类型名相同` | Bean 字段与类名同名 | 重命名字段或表名 |
| `table mode=one, but size != 1` | 单例表数据行不是 1 条 | 确保有效数据行恰好为 1 条 |
| `默认索引 id 不能导出` | 主键列被当前 `-t` 分组过滤 | 主键列 `##group` 留空或包含该目标分组 |
| `being used by another process` | 多目标并发写入同一目录 | 改为 `-x <target>.outputCodeDir=...` 分目录 |
