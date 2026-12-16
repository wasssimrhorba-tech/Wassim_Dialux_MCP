"""Windows integration checks. Requires Python 3.11+, an x64 Codex CLI and DIALux 14.1."""
from pathlib import Path
import argparse
import json
import os
import subprocess
import tempfile
import tomllib
import zipfile


def verify(installer, archive, work):
    config = work / "Codex home" / "config.toml"
    env = dict(os.environ, CODEX_HOME=str(config.parent))
    root = work / "User programs"
    version = Path("versions/0.1.0-preview.4")
    installed = root / version
    binary = installed / "bin/dialux-mcp.exe"

    def setup(*args, expected=0, extra=None, target=root):
        result = subprocess.run(
            [installer, "--quiet", "--install-root", target, *args],
            env={**env, **(extra or {})}, capture_output=True, timeout=90,
        )
        assert result.returncode == expected, (result.returncode, result.stdout, result.stderr)

    def active():
        result = subprocess.run(
            ["codex.exe", "mcp", "get", "dialux", "--json"], env=env,
            capture_output=True, timeout=30, check=True,
        )
        return json.loads(result.stdout)

    setup("--check")
    setup("--check", expected=2, extra={"PATH": os.environ["WINDIR"] + r"\System32"})
    setup("--offline", expected=2, extra={"PATH": os.environ["WINDIR"] + r"\System32"})
    assert not installed.exists() and not config.exists()
    setup("--skip-oda", extra={"ODA_FILE_CONVERTER": str(work / "missing-oda.exe")})
    assert Path(active()["transport"]["command"]) == binary
    with zipfile.ZipFile(archive) as payload:
        for item in payload.namelist():
            assert (installed / item).read_bytes() == payload.read(item), item
    original = config.read_bytes()
    setup()
    assert config.read_bytes() == original and not list(config.parent.glob("config.toml.*.bak"))
    print("PASS  Dependency handling, fresh install, identical payload and repeat install")

    # The native scene graph needs a graphics-capable Windows desktop.
    args = active()["transport"]["args"]
    dialux = Path(args[args.index("--dialux-path") + 1])
    helper = installed / "bin/dialux-native/DialuxNativeHost.dll"
    proc = subprocess.run(
        ["dotnet", helper, "bootstrap", dialux.parent, work / "Native project"],
        capture_output=True, env=env, timeout=120,
    )
    assert proc.returncode == 0, (proc.returncode, proc.stdout, proc.stderr)
    native = json.loads(proc.stdout)
    assert native["projectCreated"] and native["vendorVersion"] == "5.14.1.2", native
    print("PASS  Created a native project with the installed DIALux 5.14.1.2 host")

    example = r"""# Existing settings
[mcp_servers.other]
command = 'C:\Tools\example.exe'

[mcp_servers.dialux]
command = 'C:\Tools\dialux-mcp.exe' # keep comment
args = [
  "--project-root",
  'C:\Tools',
]
startup_timeout_sec = 92
enabled_tools = ["dialux_status"]
[mcp_servers.dialux.env]
CUSTOM_SETTING = "preserve"
"""
    config.write_text(example, encoding="utf-8")
    original = config.read_bytes()
    setup()
    entry = active()
    assert Path(entry["transport"]["command"]) == binary
    assert entry["startup_timeout_sec"] == 92 and entry["enabled_tools"] == ["dialux_status"]
    assert entry["transport"]["env"] == {"CUSTOM_SETTING": "preserve"}
    assert "# keep comment" in config.read_text(encoding="utf-8")
    assert any(f.read_bytes() == original for f in config.parent.glob("config.toml.*.bak"))
    print("PASS  Upgrade, backup and preservation of options")

    project = installed / "user-data.txt"
    project.write_bytes(b"preserve")
    setup("--remove")
    assert not binary.exists() and project.read_bytes() == b"preserve"
    current = tomllib.loads(config.read_text(encoding="utf-8"))
    assert current["mcp_servers"] == {"other": tomllib.loads(example)["mcp_servers"]["other"]}
    setup()
    assert project.read_bytes() == b"preserve" and binary.exists()
    setup("--remove")
    assert project.read_bytes() == b"preserve" and not binary.exists()

    second = work / "Another folder"
    for invalid in ("[[[", example.replace("dialux-mcp.exe", "other.exe"),
                    example.replace("startup_timeout_sec = 92", "enabled = false")):
        config.write_text(invalid, encoding="utf-8")
        setup(expected=1, target=second)
        assert not (second / version).exists()
        assert config.read_text(encoding="utf-8") == invalid

    config.write_text(example, encoding="utf-8")
    setup(target=second)
    config.write_text(example, encoding="utf-8")
    setup("--remove", target=second)
    assert not (second / version).exists()
    assert config.read_text(encoding="utf-8") == example
    print("PASS  Rollback, removal, user files and unrelated servers")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("installer", type=Path)
    parser.add_argument("portable_zip", type=Path)
    options = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="Dialux setup – À ") as temp:
        verify(options.installer.resolve(), options.portable_zip.resolve(), Path(temp))
