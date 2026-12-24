# Luban 操作规范

适用于查表、配表、校验及生成。使用原生单文件 `luban`，Windows 下为 `luban.exe`。

## 构建与测试

- 正式程序位于 [go/](go/README.md)。Windows 下从仓库根目录运行 `go -C go build -trimpath -o bin/luban.exe .`。本地使用 `go/bin/luban.exe`，发布包 `luban.zip` 中 Windows x64 使用 `luban.exe`，macOS arm64 使用 `luban`。在根目录运行 `python -X utf8 scripts/package.py` 生成合并包。
- 修改生成器后运行 `go -C go test ./...` 和[兼容性测试](tests/README.md)。工具只用 Go 实现。`tests/runtime/csharp/` 仅供下游 C# 联测使用。禁止用待测程序重写 `go/baseline.json`。

## 配表流程

1. 先用 `luban info Item` 核对目标表的字段、类型、分组和引用。跨表改动同时检查相关表，涉及枚举、复用 Bean 或多态时用 `luban schema` 从标准输出读取完整 JSON 结构。结构查询不使用 `-c`，也不创建生成目录。
2. 默认新建 UTF-8 无 BOM 的逗号分隔 CSV。仅在项目已有 XLSX 或用户指定时编辑目标 Sheet，保留 A1 标记与其他 Sheet。数据和 Schema 输入仅支持 CSV、XLSX。
3. 改表后直接执行所需的生成命令，工具在写入前严格校验全部表，包括其他目标分组。只需校验时运行 `luban`。若使用行标签过滤，同时运行不带过滤的校验以覆盖被排除的行。禁止删除校验器来绕过错误。
4. 默认使用 Bin，按项目语言选择代码目标。仅在用户要求或目标只支持 JSON 时导出 JSON。成功读取标准输出，失败读取标准错误中的 JSON，按 `file`、`sheet`、`row`、`column`、`fieldPath` 修复后重试。自动化调用不要加 `-v`。

```bash
# 工作目录下优先读取 Data，否则读取当前目录。可追加 --dataDir <目录>
luban list
luban info Item
luban get Item 1001
luban schema

# 修改后按需二选一
luban
luban -t client -c typescript-bin
```

## 安全与命名

- `datetime` 固定按 UTC+8 解析，导出 Unix 时间戳（秒），不随系统时区或夏令时变化。其他时区的时间可预先转换为 Unix 秒数，使用 `long` 填写。
- 各目标使用独立、互不嵌套的专用输出目录，禁止指向手写源码、项目根目录或输入目录。默认自动匹配数据格式并分目录写到 `Gen/<分组目标>/<目标名>/`。自定义多目标目录使用 `-x <目标>.outputCodeDir=...` 或 `-x <目标>.outputDataDir=...`。
- 首次迁移优先使用空目录。可追加 `--dryRun` 预览。不要修改 `.luban-manifest.json`。保留过期产物时用 `-x outputSaver.cleanUpOutputDir=false`。
- 普通 CSV 用 `#Item.csv`，XLSX 用 Sheet 名 `Item`，对应表 `TbItem`。子目录参与命名空间，禁止中文或空格。字段转 PascalCase 后不得与所属 Bean 同名。
- 禁用旧参数 `--conf`、`--customTemplateDir`、`-s`、`-p`、`-w`、`-l`。不得创建或编辑 `luban.conf`、`Defines/*.xml`、`__tables__.xml`。直接运行单文件程序。

## 按需查阅

- [Agent 使用说明](docs/Agent使用说明文档.md) 涵盖只读查询、目标配对、增量生成、版本校验、运行时加载和诊断。
- [数据表配置说明](docs/数据表配置说明文档.md) 提供表头、类型、校验器、索引、枚举、Bean、变体和多 Sheet 示例。
- 所有参数见 `luban --help`。诊断固定为 JSON，自动化按错误码和定位字段处理，避免匹配消息文本。
