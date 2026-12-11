"""Build desktop packages on macOS, including pinned standalone Python runtimes."""
import hashlib
import os
from pathlib import Path
import plistlib
import shutil
import struct
import subprocess
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parent
VERSION = "0.3.0"
OUT = ROOT.parent / "dist" / VERSION
GO = os.environ.get("GO_BINARY", "go")
SQLITE = Path(os.environ.get("AI_DOCTOR_SQLITE_ROOT", ROOT.parent / ".sqlite-tools"))
RUNTIMES = Path(os.environ.get("AI_DOCTOR_RUNTIME_ROOT", ROOT.parent / ".runtime"))
RUNTIME_NAMES = {
    ("darwin", "arm64"): "cpython-3.13.18-macos-aarch64-none",
    ("darwin", "amd64"): "cpython-3.13.18-macos-x86_64-none",
    ("windows", "amd64"): "cpython-3.13.18-windows-x86_64-none",
}

def build(target, system, arch):
    flags = "-s -w" + (" -H windowsgui" if system == "windows" else "")
    subprocess.run([GO, "build", "-trimpath", "-ldflags", flags, "-o", target, "."],
                   cwd=ROOT, env=os.environ | {"GOOS": system, "GOARCH": arch, "CGO_ENABLED": "0"}, check=True)

def universal(target, images):
    alignment = 1 << 14
    header = struct.pack(">II", 0xcafebabe, len(images))
    data = bytearray(alignment)
    for image in images:
        cpu, subtype = struct.unpack_from("<II", image, 4)
        data.extend(bytes(-len(data) % alignment))
        offset = len(data)
        header += struct.pack(">IIIII", cpu, subtype, offset, len(image), 14)
        data.extend(image)
    data[:len(header)] = header
    target.write_bytes(data)
    target.chmod(0o755)

def payload(dest, system, arches):
    dest.mkdir(parents=True)
    for name in ("tool_backend.py", "project_engine.py", "backup_manager.py"):
        shutil.copy2(ROOT / name, dest / name)
    shutil.copytree(ROOT / "third_party", dest / "third_party",
                    ignore=shutil.ignore_patterns("__pycache__", "*.pyc"))
    for arch in arches:
        source = RUNTIMES / RUNTIME_NAMES[system, arch]
        if not source.is_dir():
            raise RuntimeError(f"Runtime missing: {source}. See README build instructions.")
        shutil.copytree(source, dest / "python" / arch, symlinks=True,
                        ignore=shutil.ignore_patterns("__pycache__", "*.pyc"))
    for arch in arches:
        binary = "sqlite3.exe" if system=="windows" else "sqlite3"
        source=SQLITE / f"{system}-{arch}" / binary
        target=dest / "sqlite" / arch / binary
        target.parent.mkdir(parents=True,exist_ok=True)
        shutil.copy2(source,target)
    shutil.copy2(ROOT.parent / "THIRD_PARTY_NOTICES.md", dest / "THIRD_PARTY_NOTICES.md")

if __name__ == "__main__":
    for name in RUNTIME_NAMES.values():
        if not (RUNTIMES / name).is_dir():
            raise RuntimeError(f"Missing {name}. Set AI_DOCTOR_RUNTIME_ROOT after preparing runtimes.")
    OUT.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp)
        windows = work / "AI自检"
        windows.mkdir()
        build(windows / "AI自检.exe", "windows", "amd64")
        payload(windows / "resources", "windows", ["amd64"])
        shutil.copy2(ROOT.parent / "README.md", windows / "使用说明.md")
        with zipfile.ZipFile(OUT / f"AI自检-{VERSION}-Windows-x64.zip", "w", zipfile.ZIP_DEFLATED) as archive:
            for path in sorted(windows.rglob("*")):
                if path.is_file():
                    archive.write(path, path.relative_to(work))

        app = work / "AI自检.app"
        binaries = app / "Contents/MacOS"
        binaries.mkdir(parents=True)
        images = []
        for arch in ("amd64", "arm64"):
            build(work / arch, "darwin", arch)
            images.append((work / arch).read_bytes())
        universal(binaries / "ai-doctor", images)
        payload(app / "Contents/Resources", "darwin", ["amd64", "arm64"])
        with (app / "Contents/Info.plist").open("wb") as f:
            plistlib.dump(dict(CFBundleIdentifier="local.aidoctor.desktop", CFBundleName="AI自检",
                               CFBundleExecutable="ai-doctor", CFBundleVersion="3",
                               CFBundleShortVersionString=VERSION, CFBundlePackageType="APPL",
                               LSUIElement=False, LSMinimumSystemVersion="12.0"), f)
        subprocess.run(["codesign", "--deep", "--force", "--sign", "-", str(app)], check=True)
        subprocess.run(["codesign", "--verify", "--deep", "--strict", "--all-architectures", str(app)], check=True)
        subprocess.run(["ditto", "-c", "-k", "--keepParent", str(app),
                        str(OUT / f"AI自检-{VERSION}-Mac.zip")], check=True)

    with zipfile.ZipFile(OUT / f"AI自检-{VERSION}-源码.zip", "w", zipfile.ZIP_DEFLATED) as archive:
        for name in ("README.md", "THIRD_PARTY_NOTICES.md", ".gitignore", "ai-doctor", "report_compare.py", "test_doctor.py"):
            archive.write(ROOT.parent / name, f"ai-doctor-{VERSION}/{name}")
        for path in sorted(ROOT.rglob("*")):
            if path.is_file() and "__pycache__" not in path.parts:
                archive.write(path, f"ai-doctor-{VERSION}/desktop/{path.relative_to(ROOT)}")
    # Keep the user-facing documentation and verification notes in source releases.
    with zipfile.ZipFile(OUT / f"AI自检-{VERSION}-源码.zip", "a", zipfile.ZIP_DEFLATED) as archive:
        for path in sorted((ROOT.parent / "docs").rglob("*.md")):
            archive.write(path, f"ai-doctor-{VERSION}/docs/{path.relative_to(ROOT.parent / 'docs')}")
    hashes = [f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}" for path in sorted(OUT.glob("*.zip"))]
    (OUT / "SHA256SUMS.txt").write_text("\n".join(hashes) + "\n")
