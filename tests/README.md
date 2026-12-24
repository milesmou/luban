# Luban 回归测试

从仓库根目录运行。正式构建使用 Go 1.24 或更高版本。Windows 的基准测试需要 Python 3.12 和 openpyxl 3.1.5。

```powershell
$env:CGO_ENABLED = "0"
go -C go mod verify
go -C go vet ./...
go -C go test ./...
python -X utf8 scripts/package.py
python -B -X utf8 go/regression.py go/bin/luban.exe
```

`go/regression.py` 从文档提取 CSV，临时创建多工作表 Excel、字段边界和错误输入。它将命令输出、诊断字段、结构和数据哈希与 [固定基准](../go/baseline.json) 比较。固定基准通过后自动执行 [Agent 命令回归](../go/agent_checks.py)，检查 88 次 CLI 调用，复核配表手册的单表示例和 Agent 手册的预览路径，覆盖四种语言的字段命名、查询、诊断、无效命令拒绝和输出保护。Excel 用例覆盖表头顺序、纵表、显式绑定、辅助统计行、合并列 Map 的空值和重复键、TS 字段及 C# 命名冲突。Windows 发布任务运行这两组检查。固定 UTC+8 和旧时区选项的拒绝行为由 Go 单元测试单独验证。打包脚本生成 `go/bin/luban.zip`，逐字节核对两个程序和两份文档，并检查 PE x64、Mach-O arm64 和执行权限。仅在 Windows 上解压并运行帮助、版本命令和固定回归测试。

## 下游调用测试

以下测试会编译并执行生成的代码，另需 .NET 10 SDK、Node.js、TypeScript 5.9 和 Godot 4.5 或更新版本。Godot 不在 PATH 时，将环境变量 `GODOT` 设为可执行文件路径。

```powershell
python -B -X utf8 tests/scripts/lazy_tables.py go/bin/luban.exe
python -B -X utf8 tests/scripts/generated_api.py go/bin/luban.exe
```

- `lazy_tables.py` 验证 CLI、诊断、输出保护、四个代码目标、Schema 标准输出和已移除目标的拒绝行为、增量复用、ByteBuf、版本检查、全量与懒加载、异步加载、卸载和失败重试。Godot 使用真实 Bin 检查紧凑整数边界、浮点数、UTF-8、截断和尾随字节。
- `generated_api.py` 编译并执行 C#、TS、JS 和 GDScript 的 Bin 调用端，覆盖嵌套容器、三层继承、集合引用、子命名空间、单例、多索引访问和缓存失效。C# 消费端使用 [runtime/csharp/](runtime/csharp/) 中的四个运行时文件。测试脚本在临时目录创建消费端工程，测试结束后清理。构建和发布 Go 工具无需安装 .NET。

## 维护固定基准

[baseline.json](../go/baseline.json) 保存已审核的输入输出契约。回归脚本只读取该文件。新增用例时，在 [regression.py](../go/regression.py) 或 [compat.py](../go/compat.py) 中添加样例，独立核实预期值，再逐项更新相应基准并复查差异。禁止直接采用待测程序的输出覆盖基准。

## 可选的双版本比较

有另一份兼容的 Luban 可执行文件时，可以在 Windows 下执行以下命令。将第一个参数替换为实际路径。常规回归和发布无需额外的程序。

```powershell
python -B -X utf8 go/compat.py D:/tools/reference/luban.exe go/bin/luban.exe
```

脚本在临时目录中逐表比较查询和 Schema，逐字节比较 Bin。覆盖范围见[兼容性记录](compatibility.md)。
