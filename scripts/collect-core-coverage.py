#!/usr/bin/env python3
"""Collect one fresh-process Swift core profile from a compiled Go test."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("binary", "library", "fixture", "llvm-bin", "output"):
        parser.add_argument("--" + name, type=Path, required=True)
    parser.add_argument("--run", required=True, help="Go test pattern; ^$ is the startup control")
    parser.add_argument("--timeout", type=float, default=120)
    args = parser.parse_args()
    if args.timeout <= 0:
        parser.error("timeout must be positive")
    binary = args.binary.resolve(strict=True)
    library = args.library.resolve(strict=True)
    fixture = args.fixture.resolve(strict=True)
    profdata = (args.llvm_bin / "llvm-profdata").resolve(strict=True)
    cov = (args.llvm_bin / "llvm-cov").resolve(strict=True)
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    profile = out / "core.profraw"
    selected = {
        "DYLD_LIBRARY_PATH": str(library.parent),
        "SWIFTGO_CORE_LIBRARY": str(library),
        "SWIFTGO_CORE_FIXTURE": str(fixture),
        "SWIFTGO_CORE_PROFILE": str(profile),
        "LLVM_PROFILE_FILE": str(out / "other-%m-%p.profraw"),
    }
    env = os.environ.copy()
    # A second loader override would make the requested image set ambiguous.
    for name in ("DYLD_INSERT_LIBRARIES", "DYLD_FRAMEWORK_PATH"):
        if env.get(name):
            parser.error(name + " must be unset")
    env.update(selected)
    command = [str(binary), "-test.v", "-test.short", "-test.run=" + args.run]
    receipt = {
        "command": command,
        "cwd": str(out),
        "environment": selected,
        "sha256": {str(p): digest(p) for p in (binary, library, fixture, profdata, cov)},
    }
    start = time.monotonic()
    with (out / "stdout").open("wb") as stdout, (out / "stderr").open("wb") as stderr:
        try:
            result = subprocess.run(command, cwd=out, env=env, stdout=stdout,
                                    stderr=stderr, timeout=args.timeout)
            status = result.returncode
        except subprocess.TimeoutExpired:
            status = 124
    receipt.update(exit_status=status, elapsed_seconds=time.monotonic() - start)
    (out / "receipt.json").write_text(json.dumps(receipt, indent=2) + "\n")
    if status != 0:
        raise SystemExit(f"test process exited {status}; see {out}")
    output = (out / "stdout").read_text()
    if args.run != "^$" and ("--- PASS:" not in output or "--- SKIP:" in output):
        raise SystemExit("no passed test or unexpected skipped test")
    if not profile.is_file() or profile.stat().st_size == 0:
        raise SystemExit("missing or empty core profile")
    commands = [
        [str(profdata), "merge", str(profile), "-o", str(out / "core.profdata")],
        [str(cov), "export", str(library), "-instr-profile=" + str(out / "core.profdata")],
    ]
    receipt["profile_commands"] = commands
    (out / "receipt.json").write_text(json.dumps(receipt, indent=2) + "\n")
    with (out / "merge.stderr").open("wb") as stderr:
        subprocess.run(commands[0], check=True, stderr=stderr)
    with (out / "coverage.json").open("wb") as stdout, (out / "export.stderr").open("wb") as stderr:
        subprocess.run(commands[1], check=True, stdout=stdout, stderr=stderr)
    print(out)


if __name__ == "__main__":
    main()
