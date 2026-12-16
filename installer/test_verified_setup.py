"""Offline Windows regression tests for the self-contained preview 4 launcher."""
import argparse
import hashlib
import os
from pathlib import Path
import subprocess
import tempfile


def resource_offset(image, path, digest):
    # Never patch a partial match or a caller-supplied arbitrary byte sequence.
    data = path.read_bytes()
    if hashlib.sha256(data).hexdigest() != digest:
        raise ValueError(f"Unexpected resource digest for {path.name}")
    start = image.find(data)
    if start < 0 or image.find(data, start + 1) != -1:
        raise ValueError(f"Expected exactly one embedded copy of {path.name}")
    return start + len(data) // 2


def verify(wrapper, original, bundle, trusted_root, work):
    image = wrapper.read_bytes()
    offsets = {
        "setup": resource_offset(image, original,
            "7f4fe0181fc6cafe9f758b28be6fd843250f0cf74cefc35e147afc6284a32cf2"),
        "signature": resource_offset(image, bundle,
            "6c4480368f6b0dff5ff26b7545de494461f4607ea88e47a1ec908048701cc1d0"),
        "trust root": resource_offset(image, trusted_root,
            "6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66"),
    }
    home, root, cache = work / "Codex home", work / "User programs", work / "Local data"
    cache.mkdir()
    proxy = "http://127.0.0.1:1"
    env = dict(os.environ, CODEX_HOME=str(home), LOCALAPPDATA=str(cache),
               PATH=os.path.join(os.environ["WINDIR"], "System32"),
               HTTP_PROXY=proxy, HTTPS_PROXY=proxy, ALL_PROXY=proxy, NO_PROXY="")

    def run(exe, expected, *args):
        result = subprocess.run([exe, "--quiet", *args], cwd=exe.parent, env=env,
                                capture_output=True, timeout=30)
        if result.returncode != expected:
            raise AssertionError((args, expected, result.returncode, result.stdout, result.stderr))
        if root.exists() or home.exists() or any(cache.glob("Wassim-DIALux-Setup-*")):
            raise AssertionError(f"Unexpected installation, configuration or staging files after {args}")

    def copy(label, data):
        folder = work / label
        folder.mkdir()
        exe = folder / "Verified setup.exe"
        exe.write_bytes(data)
        return exe

    clean = copy("Original launcher", image)
    run(clean, 0, "--verify-only")
    run(clean, 64, "--verify-only", "--remove")
    run(clean, 64, "--invalid-option", "--offline", "--install-root", root)
    print("PASS  Standalone offline verification, argument checks and child exit code")

    for label, offset in offsets.items():
        changed = bytearray(image)
        changed[offset] ^= 1
        exe = copy(f"Changed {label}", changed)
        run(exe, 5, "--verify-only")
        run(exe, 5, "--offline", "--install-root", root)
        print(f"PASS  Changed {label} rejected before setup")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("wrapper", "original", "bundle", "trusted_root"):
        parser.add_argument(name, type=Path)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="Vérification MCP – ") as temp:
        verify(args.wrapper, args.original, args.bundle, args.trusted_root, Path(temp))
