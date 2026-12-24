# Luban Go 版

这个目录包含可独立构建的 Go 命令行工具。CSV 使用 Go 标准库读取，XLSX 使用 Excelize 读取。生成模板内嵌到可执行文件。日期固定按 UTC+8 解析。运行时无需 .NET、外部模板目录或 C# 版程序。所有生成器均由 Go 实现，内置模板位于 [templates/](templates/)。

沿用[命令行说明](../docs/Agent使用说明文档.md)和[数据表配置说明](../docs/数据表配置说明文档.md)。首次生成请在独立目录里生成，先用 `--dryRun` 核对计划。两版生成代码的源文本、诊断消息和增量缓存键有差异，交替写入同一目录会触发重新生成。

## 构建

在本目录使用 Go 1.24 或更高版本，首次构建需要下载 go.mod 中的依赖。

```powershell
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags="-s -w" -o bin/luban.exe .
.\bin\luban.exe --help
```

在 Linux 上交叉编译的命令如下。

```sh
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o bin/luban.exe .
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o bin/luban-darwin-arm64 .
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o bin/luban-linux-amd64 .
```

## 发布打包

从本目录运行 `python -X utf8 ../scripts/package.py` 交叉编译 Windows x64 和 macOS arm64，两个程序和两份中文文档会打入同一个 `bin/luban.zip`。Linux 下可使用 `python3`。

## 回归测试

以下命令在本目录运行。固定回归需要 Python 3.12 和 openpyxl 3.1.5，基准文件已随仓库提供。同一命令还会运行 Agent 命令检查，无需另行调用脚本。

```powershell
go vet ./...
go test ./...
python -B -X utf8 regression.py bin/luban.exe
```

[测试说明](../tests/README.md)介绍了打包、下游代码联测和可选的双版本比较。修改模板后需要重新构建程序，再运行相关测试。日期、校验器、复杂表结构和二进制协议的验收范围见[兼容性记录](../tests/compatibility.md)。
