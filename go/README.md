# Luban Go 版

这个目录包含可独立构建的 Go 命令行工具。CSV 使用 Go 标准库读取，XLSX 使用 Excelize 读取。生成模板内嵌到可执行文件。日期固定按 UTC+8 解析，生成代码统一为 UTF-8 无 BOM 与 LF 换行。运行时无需 .NET 或外部模板目录，内置模板位于 [templates/](templates/)。

沿用[命令行说明](../docs/Agent使用说明文档.md)和[数据表配置说明](../docs/数据表配置说明文档.md)。首次生成请在独立目录里生成，先用 `--dryRun` 核对计划。

## 构建

在本目录使用 Go 1.24 或更高版本，首次构建需要下载 `go.mod` 中的依赖。

```powershell
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags="-s -w" -o bin/luban.exe .
.\bin\luban.exe --help
```

在 Linux 上交叉编译并注入版本号的命令如下。

```sh
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -X main.version=1.0.10" -o bin/luban.exe .
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w -X main.version=1.0.10" -o bin/luban-darwin-arm64 .
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w -X main.version=1.0.10" -o bin/luban-linux-amd64 .
```

## 发布打包

从仓库根目录运行 `python -X utf8 scripts/package.py --version 1.0.10` 一次交叉编译 5 个平台并同时生成 `go/bin/luban.zip`（Windows x64 + macOS arm64 + 两份中文文档）与 `go/bin/npm/`（5 个平台 npm 包 + `@milesmou/luban` 主包）。仅打压缩包可追加 `--zip-only`。Linux 下可使用 `python3`。

## 回归测试

以下命令在本目录运行。二进制与 Excel 回归测试需要 Python 3.12 和 openpyxl 3.1.5，同一命令还会运行 Agent 命令检查，无需另行调用脚本。

```powershell
go vet ./...
go test ./...
python -B -X utf8 regression.py bin/luban.exe
```

[测试说明](../tests/README.md)介绍了打包与下游代码联测。修改模板后需要重新构建程序，再运行相关测试。日期、校验器、表结构和二进制协议的验收范围见[兼容性记录](../tests/compatibility.md)。
