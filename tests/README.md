# NativeAOT Lite tests

Run from the repository root with the .NET 10 SDK.

## Build and unit tests

```bash
dotnet build src/Luban.sln -c Release
dotnet test src/Luban.Tests/Luban.Tests.csproj -c Release --no-build
```

The solution contains the Lite CLI, its nine dependencies and the unit tests.
The tests cover pipeline isolation, schema diagnostics, variant selection and safe integer limits.

## End-to-end tests

Install the NativeAOT build tools for the host platform, Python 3 with openpyxl, Node.js,
TypeScript (tsc) and Godot 4. Set GODOT to the executable path if it is not on PATH.
The integration suite has been tested with TypeScript 5.9.3 and Godot 4.5.1.

```bash
dotnet publish src/Luban/Luban.csproj -c Release -r linux-x64
python3 tests/scripts/lazy_tables.py src/Luban/bin/Release/net10.0/linux-x64/publish/luban
```

For Windows use win-x64 and pass the published luban.exe. For Apple Silicon use osx-arm64.
The script creates isolated CSV and XLSX fixtures, checks Schema export and strict validation,
then runs generated C#, TypeScript, JavaScript and GDScript code. It tests eager
and lazy loading, async requests, batch unloading, version checks, cache invalidation,
failed reads and embedded binary decoding. It also checks CLI inspection, structured
diagnostics, output protection, dry runs and incremental table reuse. It generates all
9 code targets and both data targets in a single invocation. It checks legacy no-output
options and verifies that unsupported C# targets fail before any files are written.
It also exercises validation with no arguments, automatic input discovery, inferred data
formats, per-target output directories and rejection of retired switches. Schema inspection
remains available when row validation fails. Tests check single-line JSON, stdout/stderr
separation, short and qualified names, cross-group validation, and cell positions for
parse failures, duplicate keys, references and vertical tables.

```powershell
dotnet publish src/Luban/Luban.csproj -c Release -r win-x64
python -X utf8 tests/scripts/lazy_tables.py src/Luban/bin/Release/net10.0/win-x64/publish/luban.exe
```

The C# consumer compiles the runtime sources in `src/Luban.Tests/RuntimeSupport` alongside the generated code.
