# Luban Agent 使用说明

完整配表示例见 [数据表配置说明](./数据表配置说明文档.md)，包括跨表引用、嵌套 Bean、列表、多态和配置变体。

Luban 从 UTF-8 CSV 和 Excel 工作簿（`.xlsx`）读取表结构与数据，可查询 Schema、校验数据、生成代码和数据文件。新建表默认采用 UTF-8 CSV（无 BOM）和二进制导出。

解压 `luban.zip` 后，Windows x64 在 PowerShell 中运行 `.\luban.exe`，macOS arm64 在终端运行 `./luban`。两个程序均可独立运行，无需安装 Go 或 .NET。迁移旧脚本时，请移除时区选项，并将 C# JSON 目标改为 `cs-dotnet-json`。首次切换建议加 `--dryRun` 检查计划，生成代码文本和增量缓存键可能变化。自动化按退出码、错误码和定位字段处理诊断，避免依赖消息语言或 JSON 属性顺序。

## 1. 从配置表生成代码和数据

以下命令在项目根目录执行，假设 `luban` 已加入 PATH。在 Windows PowerShell 中使用当前目录的程序时，将命令开头的 `luban` 换成 `.\luban.exe`。运行 `luban --help` 查看全部参数，包括自定义分组和管理类名。

**旧脚本迁移。** 请移除强制加载、严格校验、增量开关、诊断格式、语言和显式 Schema 路径参数。将自定义的结构定义文件按类型改名为 `__tables__`、`__beans__` 或 `__enums__`，保留 `.csv` 或 `.xlsx` 后缀，放在输入根目录或其 `Defines` 子目录。旧参数会触发命令行错误。

默认读取当前工作目录下的 `Data`，没有该目录时读取当前目录。可用 `--dataDir <目录>` 覆盖。已有脚本若依赖扫描整个项目且存在 `Data` 子目录，请显式传入 `--dataDir .`。

- 直接运行 `luban` 会严格校验全部表，向标准输出写入 JSON 摘要，不生成文件。
- `-c` 自动匹配数据格式。多个目标共用相同格式的数据，混用 Bin 和 JSON 时各导出一份。单独用 `-d bin` 或 `-d json` 只生成数据。
- 默认输出到工作目录下的 `Gen/<分组目标>/<代码目标或数据格式>/`。分组目标默认为 `all`。显式指定的 `-d`、`outputCodeDir` 和 `outputDataDir` 优先。
- 为兼容旧脚本，仅指定代码输出目录且省略 `-d` 和数据目录时只生成代码。要同时生成数据，可补上 `-d bin` 或 `-d json`。
- 生成运行时代码或数据时始终严格校验，失败时不写入文件。数据导出自动复用未变化的表，可用 `--dryRun` 预览。`luban schema` 和 `luban info` 只读取结构，不校验数据行。

**先查后改。** 新项目可将第 4.1 节的示例保存为 `Data/#Item.csv`。已有项目用 `luban info Item` 查看字段和引用。需要枚举、复用 Bean 或完整结构时再用 `luban schema`。

**修改后直接生成。** 以下命令在写入前严格校验所有表，包括非客户端分组。生成的代码位于 `Gen/client/cs-bin/`，数据位于 `Gen/client/bin/`。只需校验时单独执行 `luban`。行标签过滤会缩小校验范围，使用过滤参数时另做一次不带过滤的校验。

```bash
luban -t client -c cs-bin
```

**每个目标使用独立的专用输出目录。** 不要把项目根目录、输入目录或手写源码目录当作输出目录。工具用 `.luban-manifest.json` 记录上次生成的文件及 SHA-256。默认只清理上次登记、本次不再生成且内容未变的文件。其他文件及目录保留。传入 `-x outputSaver.cleanUpOutputDir=false` 可保留过期产物。使用 `-o` 只生成指定表时也会保留其他文件。

首次使用新版时优先选择空目录。已有同名文件内容一致时会纳入管理，内容不同或已被手改时会停止写入，请先备份并移走冲突文件。生成前追加 `--dryRun` 预览新增、修改和删除。不要手改清单，也不要让多个进程同时写同一目录。

### 只读查询

```bash
luban list
luban info Item
luban get Item 1001
luban get Item
luban schema
```

- `list` 返回表名、主键和输入文件。单文件用 `file`，多文件用 `files`。
- `info` 返回字段类型与校验规则、主键、模式和双向引用。字段注释、分组、别名等附加信息按需出现在 `details`。`dependencies` 是本表直接引用的表，`dependents` 是直接引用本表的表。原独立依赖查询已合并到这里。
- `get` 先严格校验，再返回记录数组。省略主键返回整表，单主键未命中返回 `[]`。联合索引或多索引表请先取整表。
- `luban schema` 将表、Bean 和枚举的完整结构以 JSON 写到标准输出，不创建生成目录。需要文件时可用 `luban schema > schema.json`。自动化脚本应检查退出码，成功后再用标准输出更新已有文件。

子命令紧跟程序名，选项追加在后面，例如 `luban info Skill --dataDir Config`。短名 `Item` 和表名 `TbItem` 均可使用。重名时用 `battle.Item` 或 `battle.TbItem` 消歧。生成代码前仍需保证表短名唯一。一次只运行一个查询，不能同时生成或预览。

旧选项 `--listTables`、`--describe` 和 `--query` 仍可调用对应查询，返回新版紧凑结构。依赖查询脚本请改用 `info` 并读取双向引用数组。

### 增量生成与版本校验

```bash
luban -c typescript-bin --dataVersion 1.0.0
```

默认保留内容相同的文件及其修改时间。增量生成会在表源文件、导出结构、命令参数及已有数据文件校验值均匹配时跳过该表序列化。首次运行建立缓存，之后摘要中的 `reused` 表示复用数量。更新工作簿会影响其中的所有表。仍会读取并校验数据，代码仍会重新生成到内存。严格校验失败时不写入任何目标。

`--dataVersion` 接受 1 至 128 个英文字母、数字、点、下划线或连字符。由项目指定并在更新数据包时同步调整。工具写出纯文本文件 `luban.version`，与数据一起发布。加载时读取该文件的文本传给管理器。版本不一致时 C# 和 JS、TS 会在读表前抛出异常。GDScript 需主动检查。该版本号用于核对包版本，不能检测包内个别文件被替换的情况。不指定版本时保留原构造方式。两种方式的 Bin 和 JSON 表内容格式相同。

| 启用版本后 | 调用示例 |
| --- | --- |
| C# | `new cfg.Tables(loader, true, version)` 或 `new cfg.Tables(loader, version)` |
| JS 和 TS | `new Tables(loader, true, version)` 或 `Tables.createAsync(loaderAsync, version)` |
| GDScript | `Schema.CfgTables.check_version(version)` 返回 `true` 后再创建管理器 |

## 2. 选择生成目标

| 用途 | 代码目标 `-c` | 数据目标 `-d` |
| --- | --- | --- |
| 二进制加载 | `cs-bin`、`typescript-bin`、`javascript-bin` | `bin` |
| JSON 加载 | `cs-dotnet-json`、`typescript-json`、`javascript-json`、`gdscript-json` | `json` |

**数据文件的后缀和排版**

- `-d bin` 默认使用 `.bin`。例如 `TbItem` 输出为 `tbitem.bin`。指定 `-x bin.fileExt=bytes` 或 `-x bin.fileExt=.bytes` 可生成 `tbitem.bytes`。后缀不会改变二进制编码。第 6 节加载函数收到的文件名不含后缀，请按实际设置拼接。
- `-d json` 默认使用紧凑排版，例如 `[{"id":1,"name":"木剑"}]`。指定 `-x json.compact=false` 可生成带缩进的 JSON。此选项仅影响表数据。

```bash
luban -c cs-bin -x bin.fileExt=bytes -x outputCodeDir=Gen/Bytes/Code -x outputDataDir=Gen/Bytes/Data
luban -c gdscript-json -x json.compact=false -x outputCodeDir=Gen/Gd/Code -x outputDataDir=Gen/Gd/Data
```

C# 默认使用 `cs-bin` 搭配 `-d bin`。需要 JSON 时，使用 `cs-dotnet-json` 和 System.Text.Json，加载示例见第 6.1 节。

用 `--topModule` 设置命名空间，用 `--manager` 设置管理类名。

`-t` 可选 `all`、`client`（c）、`server`（s）、`editor`（e）。使用 `-g` 指定分组，例如 `-t custom -g c,s`。

一次生成多种语言时，在 `-c` 后列出目标即可。以下示例共用一份二进制数据。

```bash
luban -c cs-bin typescript-bin javascript-bin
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
  - 子目录名会作为命名空间，**禁止使用中文或含空格的子目录名**存放配置表。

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
多列组必须使用 `[开头,,,,结尾]` 且首尾名称一致（含 `*` 前缀）：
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
- `datetime` 固定按 UTC+8 解析，导出 Unix 时间戳（秒），不随系统时区或夏令时变化。其他时区的时间可预先转换为 Unix 秒数，使用 `long` 填写。
- 基础类型：`bool`, `byte`, `short`, `int`, `long`, `float`, `double`, `string`, `datetime`
- 可空类型：`int?`, `string?`, `MyBean?`。容器元素不可为空，不能写 `list,int?`。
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
| `set` | `"int#set=1,2,3"` / `"string#set=a,b"` | 适用于整数、字符串和枚举。枚举支持名称、别名和合法数值 |
| `size` | `"(list#size=3),int"` / `"(list#size=[1,5]),int"` | 容器长度约束（加在容器括号上） |
| `index` | `"(list#index=pid),Part"` | 列表内元素字段唯一性并生成索引 |
| `regex` | `string#regex=^[a-z0-9_]+$` | 仅适用于字符串，按 UTF-16 码元匹配，单次限时 2 秒 |
| `not-default` | `string!` 或 `string#not-default=1` | 禁止类型默认值（0 / 空串） |
| `path` | `string#path=normal;*.png` | 资源文件存在校验（需传 `-x pathValidator.rootDir=<dir>`） |

---

## 6. 加载生成的数据

### 6.1 默认全量加载

使用 C# 目标时，业务项目需要提供 Luban 运行时类型。仓库的 `tests/runtime/csharp/` 包含联测用的 `BeanBase`、`ITypeId`、`ByteBuf` 和 `StringUtil` 示例。编译该 `ByteBuf` 需要启用 `AllowUnsafeBlocks`。发布压缩包只包含工具和两份文档。

管理器只接收加载函数时，构造阶段会读取本次导出的全部表。以下示例沿用这个行为。

| 目标 | 加载示例 |
| :--- | :--- |
| **C# (`cs-bin`)** | `var tables = new cfg.Tables(f => new Luban.ByteBuf(File.ReadAllBytes($"{dir}/{f}.bin")));` |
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

小游戏平台可直接传入项目的异步资源读取函数。以下示例未指定版本，`readBytes` 返回包含 `Uint8Array` 或 `ArrayBuffer` 的 Promise。

```js
import { ByteBuf, Tables } from './schema.js'

export async function openShop(readBytes) {
    const tables = Tables.createAsync(async file => new ByteBuf(await readBytes(file + '.bin')))
    await tables.loadAsync('TbShop') // 自动加载引用的 TbItem
    await tables.loadManyAsync(['TbShop', 'TbItem'])
    await tables.reloadAsync('TbShop')
    tables.unloadMany(['TbShop', 'TbItem'])
    return tables
}
```

异步管理器按需加载，访问同步属性前需等待对应的加载完成。传入表名，加载器收到不带后缀的文件名，包含 `#output` 设置。JSON 目标使用相同 API，加载器返回解析后的数组。并发加载共享请求，失败后可重试。卸载会使涉及该表的在途批次失败，已发出的平台请求仍可能完成。重载会先卸载该表及引用它的缓存，调用方需重新获取旧引用。

每次加载都用原始数据创建新读取器，避免复用已读到末尾的游标。传入 `Uint8Array` 子视图时直接传视图本身，以保留偏移和长度。内置解码支持中文和 Emoji，无需 `TextDecoder`、DOM 或 Node.js 的 `Buffer`。长整数沿用 JS 的 `number`，精确整数范围为 ±(2⁵³ − 1)，超出范围且要求精确的编号建议使用字符串。

### 6.4 引用与缓存生命周期

- C#、TypeScript 和 JavaScript 在解析生成的对象引用时自动加载依赖。循环引用复用同一批表实例。如果加载函数抛出异常，本次新增的缓存会回滚，修复后可重试。
- 卸载物品表会同时移除直接或间接持有其对象引用的表。单独卸载商店表时，物品表仍可复用。GDScript 记录保留外键值，按需分别加载和卸载各表。
- 单表卸载返回布尔值，未缓存时返回 `false`。清空缓存后可以继续使用原管理器。
- 卸载只移除管理器持有的引用。业务代码保存的旧记录仍然有效，重载后请重新查询。加载函数应在每次调用时提供可从头读取的数据，外部资源缓存由调用方管理。

## 7. 读取校验结果

默认不输出横幅或过程日志。成功时退出码为 0，标准输出只有一条紧凑 JSON。失败时退出码为 1，标准错误输出 JSON，标准输出为空。人工排查可加 `-v`，此时日志也写入标准错误。诊断消息跟随系统语言，自动化脚本应使用 `code` 分类。

校验摘要中的 `tables` 和 `records` 表示检查的表数与记录数。生成摘要另含 `created`、`updated`、`deleted`、`unchanged`。其中 `reused` 属于 `unchanged`，统计不含内部清单。`--dryRun` 返回预计数量和 `changes` 操作路径列表，不写盘。`keptEdited` 列出保留的手改过期文件。

遍历 `errors` 查看错误。可定位到单元格时，`row` 和 `column` 从 1 开始，包含表头和首列，XLSX 同时返回 `sheet`。`field` 是字段名，`fieldPath` 是记录中的路径，`value` 以文本保留失败值，外键错误的 `target` 指向引用表。例如以下错误定位到商店表 C4。

```json
{"code":"error.validator.ref.not_found","file":"#Shop.csv","row":4,"column":3,"field":"item_id","value":"9999","target":"TbItem"}
```

单元格内的复合类型共用该格位置，联合主键冲突指向重复记录的首个键列。无法确定行列时查看 `location`、`fieldPath` 和 `message`。

| 错误关键词 | 原因 | 修复动作 |
| :--- | :--- | :--- |
| `is not valid UTF-8` / `uses encoding 'utf-16'` | CSV 编码不是 UTF-8 | 以 UTF-8（无 BOM）重新保存该 CSV |
| `不包含有效的工作表` | `A1` 未以 `##` 开头 | 检查并补全 `A1` 为 `##var` / `##column` |
| `生成的 c# 字段名与类型名相同` | Bean 字段与类名同名 | 重命名字段或表名 |
| `table mode=one, but size != 1` | 单例表数据行不是 1 条 | 确保有效数据行恰好为 1 条 |
| `默认索引 id 不能导出` | 主键列被当前 `-t` 分组过滤 | 主键列 `##group` 留空或包含该目标分组 |
| `being used by another process` | 多目标并发写入同一目录 | 改为 `-x <target>.outputCodeDir=...` 分目录 |
