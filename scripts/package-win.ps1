# Requires PowerShell 7 and a Windows x64 Go build.
param(
    [string]$Executable = "$PSScriptRoot/../go/bin/luban.exe",
    [string]$Destination = "$PSScriptRoot/../go/bin/luban-win-x64.zip"
)
$ErrorActionPreference = 'Stop'
$source = (Resolve-Path -LiteralPath $Executable).Path
$docs = Join-Path $PSScriptRoot '../docs'
$paths = @($source, "$docs/Agent使用说明文档.md", "$docs/数据表配置说明文档.md")
if ([IO.Path]::GetFileName($source) -cne 'luban.exe') { throw 'Expected luban.exe' }
$staging = New-Item -ItemType Directory -Path (Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString()))
try {
    $archive = Join-Path $staging 'luban-win-x64.zip'
    $verify = Join-Path $staging 'verify'
    Compress-Archive -LiteralPath $paths -DestinationPath $archive
    Expand-Archive -LiteralPath $archive -DestinationPath $verify
    foreach ($path in $paths) {
        $copy = Join-Path $verify ([IO.Path]::GetFileName($path))
        if ((Get-FileHash -LiteralPath $path).Hash -ne (Get-FileHash -LiteralPath $copy).Hash) {
            throw "Archive mismatch for $path"
        }
    }
    $app = Join-Path $verify 'luban.exe'
    $bytes = [IO.File]::ReadAllBytes($app)
    $pe = [BitConverter]::ToInt32($bytes, 0x3c)
    if ([BitConverter]::ToUInt32($bytes, $pe) -ne 0x4550 -or
        [BitConverter]::ToUInt16($bytes, $pe + 4) -ne 0x8664) {
        throw 'Expected a Windows x64 executable'
    }
    & $app --help
    if ($LASTEXITCODE -ne 0) { throw 'Help check failed' }
    & $app --version
    if ($LASTEXITCODE -ne 0) { throw 'Version check failed' }
    Copy-Item -LiteralPath $archive -Destination $Destination -Force
} finally {
    $tempRoot = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
    if ($staging.Parent.FullName -eq $tempRoot.TrimEnd('\', '/') -and $staging.Name -match '^[0-9a-f-]{36}$') {
        Remove-Item -LiteralPath $staging.FullName -Recurse -Force
    }
}
