"""Cross-compile both release binaries and verify the shared distribution ZIP."""
import os
from pathlib import Path
import stat
import struct
import subprocess
from tempfile import TemporaryDirectory
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

ROOT = Path(__file__).resolve().parents[1]
BIN = ROOT / "go" / "bin"
DOCS = ("Agent使用说明文档.md", "数据表配置说明文档.md")


def build(system, arch, filename):
    path = BIN / filename
    subprocess.run(
        ["go", "build", "-trimpath", "-ldflags=-s -w", "-o", str(path), "."],
        cwd=ROOT / "go", check=True,
        env=dict(os.environ, CGO_ENABLED="0", GOOS=system, GOARCH=arch),
    )
    return path.read_bytes()


def verify(path, files):
    with ZipFile(path) as archive:
        if archive.namelist() != list(files):
            raise ValueError("Unexpected ZIP contents")
        for name, data in files.items():
            if archive.read(name) != data:
                raise ValueError(f"Archive mismatch: {name}")
        mac = archive.getinfo("luban")
        if mac.create_system != 3 or stat.S_IMODE(mac.external_attr >> 16) != 0o755:
            raise ValueError("Missing macOS executable permissions")
        windows = archive.read("luban.exe")
        pe = struct.unpack_from("<I", windows, 0x3C)[0]
        if windows[:2] != b"MZ" or windows[pe:pe+6] != b"PE\0\0\x64\x86":
            raise ValueError("Expected Windows x64 PE")
        # Little-endian Mach-O 64, CPU_TYPE_ARM64, MH_EXECUTE.
        if struct.unpack_from("<II4xI", archive.read("luban")) != (0xFEEDFACF, 0x0100000C, 2):
            raise ValueError("Expected macOS arm64 executable")


def main():
    BIN.mkdir(exist_ok=True)
    files = {
        "luban.exe": build("windows", "amd64", "luban.exe"),
        "luban": build("darwin", "arm64", "luban-darwin-arm64"),
        **{name: (ROOT / "docs" / name).read_bytes() for name in DOCS},
    }
    with TemporaryDirectory(dir=BIN) as temp:
        path = Path(temp) / "luban.zip"
        with ZipFile(path, "w") as archive:
            for name, data in files.items():
                info = ZipInfo(name)
                info.create_system = 3
                mode = 0o644 if name in DOCS else 0o755
                info.external_attr = (stat.S_IFREG | mode) << 16
                archive.writestr(info, data, compress_type=ZIP_DEFLATED)
        verify(path, files)
        print(path.replace(BIN / "luban.zip"))


if __name__ == "__main__":
    main()
