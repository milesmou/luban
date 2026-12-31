"""Cross-compile Luban binaries once and package both luban.zip and @milesmou/luban npm packages."""
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import stat
import struct
import subprocess
from tempfile import TemporaryDirectory
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

ROOT = Path(__file__).resolve().parents[1]
BIN = ROOT / "go" / "bin"
NPM_ROOT = BIN / "npm"
DOCS = ("Agent使用说明文档.md", "数据表配置说明文档.md")

EXAMPLES = ("_examples/Item.csv", "_examples/Shop.csv", "_examples/Spawn.csv")


def example_csv(name: str) -> bytes:
    # Preserve BOM and Excel line endings regardless of checkout configuration.
    text = (ROOT / name).read_text(encoding="utf-8-sig")
    return text.replace("\n", "\r\n").encode("utf-8-sig")


SCOPE = "@milesmou"
MAIN_PKG_NAME = f"{SCOPE}/luban"
REPO_URL = "git+https://github.com/milesmou/luban.git"
HOMEPAGE_URL = "https://github.com/milesmou/luban#readme"
BUGS_URL = "https://github.com/milesmou/luban/issues"

SEMVER_RE = re.compile(r"^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$")

# (npm_suffix, npm_os, npm_cpu, goos, goarch, binary_name)
TARGETS = [
    ("win32-x64", "win32", "x64", "windows", "amd64", "luban.exe"),
    ("darwin-arm64", "darwin", "arm64", "darwin", "arm64", "luban"),
    ("darwin-x64", "darwin", "x64", "darwin", "amd64", "luban"),
    ("linux-x64", "linux", "x64", "linux", "amd64", "luban"),
    ("linux-arm64", "linux", "arm64", "linux", "arm64", "luban"),
]


def default_version() -> str:
    main_go = (ROOT / "go" / "main.go").read_text(encoding="utf-8")
    match = re.search(r'^var version = "([^"]+)"', main_go, re.MULTILINE)
    if not match:
        raise ValueError("Cannot locate default version in go/main.go")
    return match.group(1)


def verify_binary(data: bytes, goos: str, goarch: str) -> None:
    if goos == "windows" and goarch == "amd64":
        pe = struct.unpack_from("<I", data, 0x3C)[0]
        if data[:2] != b"MZ" or data[pe:pe + 6] != b"PE\0\0\x64\x86":
            raise ValueError("Expected Windows x64 PE executable")
    elif goos == "darwin" and goarch == "arm64":
        if struct.unpack_from("<II4xI", data) != (0xFEEDFACF, 0x0100000C, 2):
            raise ValueError("Expected macOS arm64 Mach-O executable")
    elif goos == "darwin" and goarch == "amd64":
        if struct.unpack_from("<II4xI", data) != (0xFEEDFACF, 0x01000007, 2):
            raise ValueError("Expected macOS x64 Mach-O executable")
    elif goos == "linux" and goarch == "amd64":
        # ELF 64-bit little-endian, e_machine = EM_X86_64 (0x3E)
        if data[:5] != b"\x7fELF\x02" or struct.unpack_from("<H", data, 18)[0] != 0x3E:
            raise ValueError("Expected Linux x64 ELF executable")
    elif goos == "linux" and goarch == "arm64":
        # ELF 64-bit little-endian, e_machine = EM_AARCH64 (0xB7)
        if data[:5] != b"\x7fELF\x02" or struct.unpack_from("<H", data, 18)[0] != 0xB7:
            raise ValueError("Expected Linux arm64 ELF executable")


def build_binary(go_cmd: str, version: str, goos: str, goarch: str, dest: Path) -> bytes:
    dest.parent.mkdir(parents=True, exist_ok=True)
    ldflags = f"-s -w -X main.version={version}"
    subprocess.run(
        [go_cmd, "build", "-trimpath", f"-ldflags={ldflags}", "-o", str(dest), "."],
        cwd=ROOT / "go",
        check=True,
        env=dict(os.environ, CGO_ENABLED="0", GOOS=goos, GOARCH=goarch),
    )
    data = dest.read_bytes()
    verify_binary(data, goos, goarch)
    if goos != "windows":
        dest.chmod(dest.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)
    return data


def write_json(path: Path, payload: dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(payload, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")


def write_text(path: Path, content: str, executable: bool = False) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8", newline="\n")
    if executable:
        path.chmod(path.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)


def build_zip(binaries: dict[str, bytes]) -> Path:
    BIN.mkdir(parents=True, exist_ok=True)
    files = {
        "luban.exe": binaries["win32-x64"],
        "luban": binaries["darwin-arm64"],
        **{name: (ROOT / "docs" / name).read_bytes() for name in DOCS},
        **{name: example_csv(name) for name in EXAMPLES},
    }
    with TemporaryDirectory(dir=BIN) as temp:
        path = Path(temp) / "luban.zip"
        with ZipFile(path, "w") as archive:
            for name, data in files.items():
                info = ZipInfo(name)
                info.create_system = 3
                mode = 0o755 if name in ("luban", "luban.exe") else 0o644
                info.external_attr = (stat.S_IFREG | mode) << 16
                archive.writestr(info, data, compress_type=ZIP_DEFLATED)
        with ZipFile(path) as archive:
            if archive.namelist() != list(files):
                raise ValueError("Unexpected ZIP contents")
            for name, data in files.items():
                if archive.read(name) != data:
                    raise ValueError(f"Archive mismatch: {name}")
            mac = archive.getinfo("luban")
            if mac.create_system != 3 or stat.S_IMODE(mac.external_attr >> 16) != 0o755:
                raise ValueError("Missing macOS executable permissions")
            verify_binary(archive.read("luban.exe"), "windows", "amd64")
            verify_binary(archive.read("luban"), "darwin", "arm64")
        return path.replace(BIN / "luban.zip")


def build_platform_package(version: str, suffix: str, npm_os: str, npm_cpu: str, goos: str, binary_name: str, data: bytes) -> Path:
    pkg_dir = NPM_ROOT / f"luban-{suffix}"
    if pkg_dir.exists():
        shutil.rmtree(pkg_dir)
    bin_path = pkg_dir / "bin" / binary_name
    bin_path.parent.mkdir(parents=True, exist_ok=True)
    bin_path.write_bytes(data)
    if goos != "windows":
        bin_path.chmod(bin_path.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)

    license_src = ROOT / "LICENSE"
    if license_src.exists():
        shutil.copy2(license_src, pkg_dir / "LICENSE")

    pkg_name = f"{SCOPE}/luban-{suffix}"
    write_json(
        pkg_dir / "package.json",
        {
            "name": pkg_name,
            "version": version,
            "description": f"Prebuilt {npm_os} {npm_cpu} binary for {MAIN_PKG_NAME}.",
            "license": "MIT",
            "repository": {"type": "git", "url": REPO_URL},
            "homepage": HOMEPAGE_URL,
            "bugs": {"url": BUGS_URL},
            "os": [npm_os],
            "cpu": [npm_cpu],
            "files": ["bin", "LICENSE", "README.md"],
            "publishConfig": {"access": "public"},
        },
    )
    write_text(
        pkg_dir / "README.md",
        f"# `{pkg_name}`\n\n"
        f"This is the prebuilt `{npm_os}-{npm_cpu}` binary package for [`{MAIN_PKG_NAME}`]({HOMEPAGE_URL}).\n"
        f"Install `{MAIN_PKG_NAME}` instead of installing this package directly.\n",
    )
    return pkg_dir


def build_main_package(version: str) -> Path:
    pkg_dir = NPM_ROOT / "luban"
    if pkg_dir.exists():
        shutil.rmtree(pkg_dir)
    pkg_dir.mkdir(parents=True, exist_ok=True)

    for doc_name in ("LICENSE", "README.md"):
        src = ROOT / doc_name
        if not src.exists():
            raise FileNotFoundError(f"Required package file missing: {src}")
        shutil.copy2(src, pkg_dir / doc_name)

    docs_out = pkg_dir / "docs"
    docs_out.mkdir(parents=True, exist_ok=True)
    for doc_name in DOCS:
        src = ROOT / "docs" / doc_name
        if not src.exists():
            raise FileNotFoundError(f"Required Agent doc missing: {src}")
        shutil.copy2(src, docs_out / doc_name)

    (pkg_dir / "_examples").mkdir()
    for name in EXAMPLES:
        (pkg_dir / name).write_bytes(example_csv(name))

    optional_deps = {f"{SCOPE}/luban-{suffix}": version for suffix, *_ in TARGETS}
    target_map = {
        f"{npm_os}-{npm_cpu}": {"pkg": f"{SCOPE}/luban-{suffix}", "bin": f"bin/{binary_name}"}
        for suffix, npm_os, npm_cpu, _goos, _goarch, binary_name in TARGETS
    }

    write_json(
        pkg_dir / "package.json",
        {
            "name": MAIN_PKG_NAME,
            "version": version,
            "description": "Single-binary Luban game configuration CLI for AI agents and cross-platform games (TypeScript, JavaScript, C#, GDScript).",
            "license": "MIT",
            "repository": {"type": "git", "url": REPO_URL},
            "homepage": HOMEPAGE_URL,
            "bugs": {"url": BUGS_URL},
            "keywords": [
                "luban",
                "game-config",
                "data-table",
                "csv",
                "xlsx",
                "typescript",
                "pixi-cross",
                "ai-agent",
            ],
            "engines": {"node": ">=18.0.0"},
            "main": "index.js",
            "types": "index.d.ts",
            "bin": {"luban": "bin/luban.js"},
            "files": ["bin", "docs", "_examples", "index.js", "index.d.ts", "LICENSE", "README.md"],
            "optionalDependencies": optional_deps,
            "publishConfig": {"access": "public"},
        },
    )

    index_js = f"""'use strict';

const fs = require('node:fs');
const path = require('node:path');
const {{ spawnSync }} = require('node:child_process');

const PLATFORM_TARGETS = {json.dumps(target_map, indent=2)};

function getLubanBinaryPath() {{
  const override = process.env.LUBAN_BIN && process.env.LUBAN_BIN.trim();
  if (override) {{
    if (!fs.existsSync(override)) {{
      throw new Error(`LUBAN_BIN points to a missing file: ${{override}}`);
    }}
    return path.resolve(override);
  }}

  const key = `${{process.platform}}-${{process.arch}}`;
  const target = PLATFORM_TARGETS[key];
  if (!target) {{
    const supported = Object.keys(PLATFORM_TARGETS).join(', ');
    throw new Error(
      `Unsupported platform "${{key}}" for {MAIN_PKG_NAME}. Supported targets: ${{supported}}. ` +
      `Set LUBAN_BIN to use a custom luban executable.`
    );
  }}

  try {{
    return require.resolve(`${{target.pkg}}/${{target.bin}}`);
  }} catch (err) {{
    throw new Error(
      `Failed to locate platform binary package "${{target.pkg}}" for {MAIN_PKG_NAME}. ` +
      `Ensure optionalDependencies are enabled (do not pass --no-optional) and reinstall dependencies, ` +
      `or set LUBAN_BIN to a local luban executable.`
    );
  }}
}}

function runLuban(args, options = {{}}) {{
  const binPath = getLubanBinaryPath();
  return spawnSync(binPath, args, {{
    stdio: 'inherit',
    ...options,
  }});
}}

module.exports = {{
  PLATFORM_TARGETS,
  getLubanBinaryPath,
  runLuban,
}};
"""

    index_dts = """import type { SpawnSyncOptions, SpawnSyncReturns } from 'node:child_process';

export interface LubanPlatformTarget {
  pkg: string;
  bin: string;
}

export declare const PLATFORM_TARGETS: Record<string, LubanPlatformTarget>;

/** Resolves the platform-specific luban executable path (or `process.env.LUBAN_BIN`). */
export declare function getLubanBinaryPath(): string;

/** Synchronously executes the resolved luban binary with the given CLI arguments. */
export declare function runLuban(
  args: string[],
  options?: SpawnSyncOptions,
): SpawnSyncReturns<Buffer | string>;
"""

    bin_js = """#!/usr/bin/env node
'use strict';

const { runLuban } = require('../index.js');

try {
  const result = runLuban(process.argv.slice(2));
  if (result.error) {
    throw result.error;
  }
  if (result.signal) {
    process.kill(process.pid, result.signal);
  }
  process.exit(result.status ?? 1);
} catch (err) {
  const message = err && err.message ? err.message : String(err);
  process.stderr.write(`${message}\\n`);
  process.exit(1);
}
"""

    write_text(pkg_dir / "index.js", index_js)
    write_text(pkg_dir / "index.d.ts", index_dts)
    write_text(pkg_dir / "bin" / "luban.js", bin_js, executable=True)
    return pkg_dir


def main() -> None:
    parser = argparse.ArgumentParser(description="Cross-compile Luban and package luban.zip and @milesmou/luban npm packages.")
    parser.add_argument("--version", default=None, help="SemVer version (defaults to version in go/main.go)")
    parser.add_argument("--go", default=os.environ.get("GO", "go"), help="Path to go executable")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--zip-only", action="store_true", help="Only build go/bin/luban.zip (win32-x64 + darwin-arm64)")
    mode.add_argument("--npm-only", action="store_true", help="Only build go/bin/npm packages")
    args = parser.parse_args()

    version = (args.version or default_version()).lstrip("v")
    if not SEMVER_RE.match(version):
        raise SystemExit(f"Invalid SemVer version: {args.version!r}")

    selected = [t for t in TARGETS if not args.zip_only or t[0] in ("win32-x64", "darwin-arm64")]
    BIN.mkdir(parents=True, exist_ok=True)
    binaries: dict[str, bytes] = {}
    with TemporaryDirectory(dir=BIN) as stage:
        stage_dir = Path(stage)
        for suffix, _npm_os, _npm_cpu, goos, goarch, binary_name in selected:
            binaries[suffix] = build_binary(args.go, version, goos, goarch, stage_dir / suffix / binary_name)

    # Also drop local host-friendly Windows / macOS binaries into go/bin/ for convenience.
    if "win32-x64" in binaries:
        (BIN / "luban.exe").write_bytes(binaries["win32-x64"])
    if "darwin-arm64" in binaries:
        mac_bin = BIN / "luban-darwin-arm64"
        mac_bin.write_bytes(binaries["darwin-arm64"])
        mac_bin.chmod(mac_bin.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)

    result: dict[str, object] = {"version": version}
    if not args.npm_only:
        zip_path = build_zip(binaries)
        result["zip"] = str(zip_path.relative_to(ROOT)).replace("\\", "/")
    if not args.zip_only:
        NPM_ROOT.mkdir(parents=True, exist_ok=True)
        built_dirs = [
            build_platform_package(version, suffix, npm_os, npm_cpu, goos, binary_name, binaries[suffix])
            for suffix, npm_os, npm_cpu, goos, _goarch, binary_name in TARGETS
        ]
        built_dirs.append(build_main_package(version))
        result["packages"] = [str(p.relative_to(ROOT)).replace("\\", "/") for p in built_dirs]

    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
