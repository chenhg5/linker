#!/usr/bin/env python3
"""Install this unpacked extension and its restricted local CLI bridge."""
import base64
import hashlib
import json
from pathlib import Path
import shutil
import sys


def install(destination=None):
    source = Path(__file__).resolve().parent.parent
    manifest = json.loads((source / "extension/manifest.json").read_text())
    extension_id = "".join(chr(97 + int(n, 16)) for n in hashlib.sha256(base64.b64decode(manifest["key"])).hexdigest()[:32])
    root = Path(destination) if destination else Path.home() / "Library/Application Support/Linker Launcher"
    root.mkdir(parents=True, exist_ok=True)
    root.chmod(0o700)
    shutil.copytree(source / "extension", root / "extension", dirs_exist_ok=True)
    native = root / "native"
    native.mkdir(exist_ok=True)
    native.chmod(0o700)
    shutil.copy2(source / "native/host.py", native / "host.py")
    linker = shutil.which("linker")
    for candidate in [Path.home() / ".local/bin/linker", Path("/Applications/Linker.app/Contents/Resources/linker")]:
        if not linker and candidate.is_file():
            linker = str(candidate)
    if not linker:
        raise SystemExit("Linker CLI not found. Please install/open Linker first.")
    origin = f"chrome-extension://{extension_id}/"
    (native / "config.json").write_text(json.dumps({"origin": origin, "linker": linker}) + "\n")
    (native / "config.json").chmod(0o600)
    executable = native / "run-host"
    # Shell quoting is deliberately avoided: exec Python directly using a Python wrapper.
    executable.write_text(f"#!{sys.executable}\nimport runpy\nrunpy.run_path({str(native / 'host.py')!r}, run_name='__main__')\n")
    executable.chmod(0o700)
    host = {"name": "dev.linker.launcher", "description": "Linker Profile Launcher", "path": str(executable), "type": "stdio", "allowed_origins": [origin]}
    for user_data in [Path.home() / "Library/Application Support/Dia/User Data", Path.home() / "Library/Application Support/Google/Chrome"]:
        directory = user_data / "NativeMessagingHosts"
        directory.mkdir(parents=True, exist_ok=True)
        target = directory / "dev.linker.launcher.json"
        target.write_text(json.dumps(host, indent=2) + "\n")
        target.chmod(0o600)
    print(json.dumps({"extension_id": extension_id, "extension_folder": str(root / 'extension'), "launcher_url": origin + "launcher.html", "note": "Load the extension folder in Dia's Extensions > Developer mode > Load unpacked. Install it separately in each independent Profile."}, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    install()
