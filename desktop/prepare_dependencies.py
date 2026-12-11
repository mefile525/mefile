"""Build-time downloads. End users receive everything in the desktop ZIP."""
import csv
import hashlib
import io
import os
from pathlib import Path
import subprocess
import urllib.request
import zipfile

ROOT = Path(__file__).resolve().parent.parent
RUNTIME_ROOT = Path(os.environ.get("AI_DOCTOR_RUNTIME_ROOT", ROOT / ".runtime"))
SQLITE_ROOT = Path(os.environ.get("AI_DOCTOR_SQLITE_ROOT", ROOT / ".sqlite-tools"))
SQLITE_HASHES = {
    "sqlite-tools-osx-arm64-3550000.zip": ("darwin-arm64", "0317daee1cd64cae4f4e2dd7b973ee5a1a2cb1cbdd070bfc8e14b86be36a0510"),
    "sqlite-tools-osx-x64-3550000.zip": ("darwin-amd64", "33dcccff02e5f94fdc3e716e73e065a6fc8905c584c1f5ebc07382a8dce2dbb2"),
    "sqlite-tools-win-x64-3550000.zip": ("windows-amd64", "44f171f4e6a60b71f07863c30047862cf0a0d0dc980e9db2c11bb14ed447d890"),
}

def prepare():
    subprocess.run(["uv", "python", "install", "--install-dir", str(RUNTIME_ROOT), "--no-bin",
                    "cpython-3.13.18-macos-aarch64-none", "cpython-3.13.18-macos-x86_64-none",
                    "cpython-3.13.18-windows-x86_64-none"], check=True)
    html = urllib.request.urlopen("https://www.sqlite.org/download.html", timeout=30).read().decode()
    found = set()
    for line in html.splitlines():
        if not line.startswith("PRODUCT,"):
            continue
        row = next(csv.reader([line]))
        path = row[2]
        name = path.rsplit("/", 1)[-1]
        if name not in SQLITE_HASHES:
            continue
        system, expected = SQLITE_HASHES[name]
        data = urllib.request.urlopen("https://www.sqlite.org/" + path, timeout=90).read()
        if hashlib.sha3_256(data).hexdigest() != expected:
            raise RuntimeError("SQLite download checksum mismatch")
        with zipfile.ZipFile(io.BytesIO(data)) as archive:
            binary = next(n for n in archive.namelist() if n.rsplit("/", 1)[-1] in ("sqlite3", "sqlite3.exe"))
            target = SQLITE_ROOT / system / binary.rsplit("/", 1)[-1]
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(archive.read(binary))
            target.chmod(0o755)
        found.add(name)
    if found != set(SQLITE_HASHES):
        raise RuntimeError("Pinned SQLite version unavailable on current download page. Use archived verified tools and AI_DOCTOR_SQLITE_ROOT.")

if __name__ == "__main__":
    prepare()
