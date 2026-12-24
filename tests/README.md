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

Install the NativeAOT build tools for the host platform, Python 3, Node.js,
TypeScript (tsc) and Godot 4. Set GODOT to the executable path if it is not on PATH.
The integration suite has been tested with TypeScript 5.9.3 and Godot 4.5.1.

```bash
dotnet publish src/Luban/Luban.csproj -c Release -r linux-x64
python3 tests/scripts/lazy_tables.py src/Luban/bin/Release/net10.0/linux-x64/publish/luban
```

For Windows use win-x64 and pass the published luban.exe. For Apple Silicon use osx-arm64.
The script creates isolated CSV fixtures, checks Schema export and strict validation,
then runs generated C#, TypeScript, JavaScript and GDScript code. It tests eager
and lazy loading, cache invalidation, failed reads and embedded binary decoding.

The legacy fixtures, goldens and template-based integration sources are retained
for reference only. The active C# runtime fixtures live in src/Luban.Tests/RuntimeSupport.
