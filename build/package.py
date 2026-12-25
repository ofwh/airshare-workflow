#!/usr/bin/env python3
"""Bundle the workflow sources with both macOS executables."""
import plistlib
import argparse
import subprocess
import tempfile
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("version", nargs="?", default="dev")
version = parser.parse_args().version
repo = Path(__file__).resolve().parents[1]
root = repo / "workflow"
dist = repo / "dist"
builds = {arch: dist / f"air-share-darwin-{arch}.zip" for arch in ("arm64", "amd64")}
if not all(path.is_file() for path in builds.values()):
    parser.error("Run ./build/build.sh --macos first")

with tempfile.TemporaryDirectory() as stage:
    panel = Path(stage) / "air-share-panel"
    subprocess.run([
        "xcrun", "clang", "-arch", "arm64", "-arch", "x86_64",
        "-mmacosx-version-min=12.0", "-fobjc-arc", "-O2",
        "-framework", "Cocoa", "-framework", "QuartzCore",
        str(repo / "src/panel/main.m"), "-o", str(panel)
    ], check=True)
    subprocess.run(["codesign", "--force", "--sign", "-", str(panel)], check=True)
    with ZipFile(dist / "air-share.alfredworkflow", "w", ZIP_DEFLATED) as archive:
        archive.write(panel, "air-share-panel")
        for path in sorted(root.rglob("*")):
            relative = path.relative_to(root)
            if any(part.startswith(".") for part in relative.parts):
                continue
            if not path.is_file() or path.is_symlink() or path.name == "prefs.plist":
                continue
            if relative.as_posix() == "info.plist" and version != "dev":
                info = plistlib.loads(path.read_bytes())
                info["version"] = version
                archive.writestr("info.plist", plistlib.dumps(info))
            else:
                archive.write(path, relative)
        for arch, path in builds.items():
            with ZipFile(path) as cli:
                binary = cli.getinfo("air-share")
                data = cli.read(binary)
                binary.filename = f"air-share-{arch}"
                archive.writestr(binary, data, compress_type=ZIP_DEFLATED)
