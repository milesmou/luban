# Luban 回归测试

从仓库根目录运行。正式构建使用 Go 1.24 或更高版本。Windows 的回归测试需要 Python 3.12 和 openpyxl 3.1.5。

```powershell
$env:CGO_ENABLED = "0"
go -C go mod verify
go -C go vet ./...
go -C go test ./...
python -X utf8 scripts/package.py
python -B -X utf8 go/regression.py go/bin/luban.exe
```

- `go test ./...` 包含核心单测（`go/main_test.go`）与原生 Go 契约测试（`go/contract_test.go`），覆盖紧凑整数、固定 UTC+8、字段解析与校验边界、Go RE2 正则、原始 UTF-8 输出、嵌套容器、`vec2`/`vec3`、C# 单文件 `Schema.cs`（`.NET`/`Unity` 向量切换与 `--file`）、输出归属保护以及已移除特性拒绝。
- `go/regression.py` 验证编译后可执行文件的多工作表 Excel 日期/公式缓存读取、手册 CSV 样例全目标生成，并自动执行 [Agent 命令回归](../go/agent_checks.py)，复核配表手册单表示例和 Agent 手册预览路径、四种语言字段命名、`##global` 全局纵表、`vec2`/`vec3`、查询、诊断、已移除选项与元定义文件拒绝以及输出保护。Windows 发布任务运行这两组检查。
- 打包脚本 `scripts/package.py` 一次交叉编译 5 个平台，同时生成并逐字节校验 `go/bin/luban.zip` 与 `go/bin/npm/`，检查 PE x64、Mach-O、ELF 头和执行权限。仅在 Windows 上解压并运行帮助、版本命令和回归测试。

## 模糊测试与查询基准

在仓库根目录运行以下命令。模糊测试从内置的类型、标签、索引和容器样例开始，失败时按 Go 输出的命令重放输入并保留回归样例。基准自动创建 1 万行 CSV，报告单键、分页、筛选计数的耗时和内存分配。比较同一机器上的多轮结果。

```powershell
go -C go test -run '^$' -fuzz '^FuzzDefinition$' -fuzztime=15s
go -C go test -run '^$' -bench 'Benchmark(Query|LargeTables)$' -benchmem
```

分支推送和 PR 触发 Check Luban，在 Linux 上运行 Go 检查、模糊测试与基准，在 Windows 上运行 CLI 回归和下游调用测试。Release Go 还会对解压后的 Windows 发布程序执行下游调用测试，通过后才发布。

## 下游调用测试

以下测试会编译并执行生成的代码，另需 .NET 10 SDK、Node.js、TypeScript 5.9 和 Godot 4.5 或更新版本。Godot 不在 PATH 时，将环境变量 `GODOT` 设为可执行文件路径。

```powershell
python -B -X utf8 tests/scripts/lazy_tables.py go/bin/luban.exe
python -B -X utf8 tests/scripts/generated_api.py go/bin/luban.exe
```

- `lazy_tables.py` 验证 CLI、诊断、输出保护、四个单文件代码目标、Schema 标准输出和已移除目标/选项的拒绝行为、按表增量复用、ByteBuf、全量与懒加载、异步加载、卸载和失败重试。Godot 使用真实 Bin 检查紧凑整数边界、浮点数、UTF-8、截断和尾随字节。
- `generated_api.py` 编译并执行 C#（分别验证 `.NET` 与 `Unity` 向量模式，单文件 `Schema.cs`，零外部运行时依赖、无需 `AllowUnsafeBlocks`）、TS（含 `string#set` 字面量联合类型）、JS 和 GDScript 的 Bin 调用端，覆盖嵌套容器、`vec2`/`vec3`（含可空与容器嵌套）、外键直查、子命名空间、单例（`##global`）、单索引与联合索引访问、原始字节 loader 和独立卸载。测试脚本在临时目录创建消费端工程，测试结束后清理。构建和发布 Go 工具无需安装 .NET。

命令行回归还会检查帮助与随包手册中的参数、短参数冲突、分组隔离、CSV 整理前后的值与幂等性、Excel 风险分组上限、外键类型变化时的 Bin 缓存失效和 Map 键值语法。所有写入测试均在临时目录执行。
