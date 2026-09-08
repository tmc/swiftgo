#!/usr/bin/env python3
"""Collect one fresh-process Swift core profile from a compiled Go test."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import time


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def validate_export(path):
    """Require a full LLVM export with file and function region records."""
    with path.open() as f:
        export = json.load(f)
    if (not isinstance(export, dict)
            or export.get("type") != "llvm.coverage.json.export"
            or not isinstance(export.get("version"), str) or not export["version"]):
        raise ValueError("invalid coverage export metadata")
    data = export.get("data")
    if not isinstance(data, list) or not data:
        raise ValueError("empty coverage export")
    for item in data:
        if not isinstance(item, dict):
            raise ValueError("invalid coverage data")
        files, functions = item.get("files"), item.get("functions")
        if (not isinstance(files, list) or not files
                or not isinstance(functions, list) or not functions):
            raise ValueError("coverage export requires files and functions")
        for file in files:
            if (not isinstance(file, dict) or not isinstance(file.get("filename"), str)
                    or not file["filename"]
                    or not isinstance(file.get("segments"), list)
                    or not isinstance(file.get("summary"), dict)):
                raise ValueError("invalid or summary-only coverage file")
        for function in functions:
            if (not isinstance(function, dict) or not isinstance(function.get("name"), str)
                    or not function["name"]
                    or not isinstance(function.get("filenames"), list)
                    or not function["filenames"]
                    or any(not isinstance(f, str) or not f for f in function["filenames"])
                    or type(function.get("count")) is not int or function["count"] < 0
                    or not isinstance(function.get("regions"), list) or not function["regions"]):
                raise ValueError("invalid coverage function")
            for region in function["regions"]:
                if (not isinstance(region, list) or len(region) != 8
                        or any(type(n) is not int or n < 0 for n in region)):
                    raise ValueError("invalid coverage region")
        totals = item.get("totals")
        for name in ("functions", "lines", "regions"):
            total = totals.get(name) if isinstance(totals, dict) else None
            if (not isinstance(total, dict) or type(total.get("count")) is not int
                    or type(total.get("covered")) is not int
                    or not 0 <= total["covered"] <= total["count"]):
                raise ValueError("invalid coverage totals")
        if totals["regions"]["count"] == 0:
            raise ValueError("coverage export has no code regions")


def collect(args, out, receipt, save):
    def stage(name, action):
        receipt["stages"][name] = {"status": "running"}
        save()
        try:
            action()
        except (Exception, KeyboardInterrupt) as error:
            receipt["stages"][name].update(status="failed", error=str(error))
            raise
        receipt["stages"][name]["status"] = "complete"
        save()

    def run(name, command, **kwargs):
        start = time.monotonic()
        status = None
        try:
            status = subprocess.run(command, timeout=args.timeout, **kwargs).returncode
        except subprocess.TimeoutExpired:
            status = 124
        finally:
            elapsed = time.monotonic() - start
            receipt["stages"][name].update(exit_status=status, elapsed_seconds=elapsed)
            if name == "child":
                # Historical fields describe only the Go child, not collection.
                receipt.update(exit_status=status, elapsed_seconds=elapsed)
        if status != 0:
            raise ValueError(f"{name} process exited {status}")

    binary = args.binary.resolve(strict=True)
    library = args.library.resolve(strict=True)
    fixture = args.fixture.resolve(strict=True)
    profdata = (args.llvm_bin / "llvm-profdata").resolve(strict=True)
    cov = (args.llvm_bin / "llvm-cov").resolve(strict=True)
    profile = out / "core.profraw"
    selected = {
        "DYLD_LIBRARY_PATH": str(library.parent),
        "SWIFTGO_CORE_LIBRARY": str(library),
        "SWIFTGO_CORE_FIXTURE": str(fixture),
        "SWIFTGO_CORE_PROFILE": str(profile),
        "LLVM_PROFILE_FILE": str(out / "other-%m-%p.profraw"),
    }
    env = os.environ.copy()
    for name in ("DYLD_INSERT_LIBRARIES", "DYLD_FRAMEWORK_PATH"):
        if env.get(name):
            raise ValueError(name + " must be unset")
    env.update(selected)
    command = [str(binary), "-test.v", "-test.short", "-test.run=" + args.run]
    commands = [
        [str(profdata), "merge", str(profile), "-o", str(out / "core.profdata")],
        [str(cov), "export", str(library), "-instr-profile=" + str(out / "core.profdata")],
    ]
    receipt.update(command=command, cwd=str(out), environment=selected,
                   sha256={str(p): digest(p) for p in (binary, library, fixture, profdata, cov)},
                   profile_commands=commands)
    with (out / "stdout").open("wb") as stdout, (out / "stderr").open("wb") as stderr:
        stage("child", lambda: run("child", command, cwd=out, env=env, stdout=stdout, stderr=stderr))

    def validate_child():
        output = (out / "stdout").read_text()
        if args.run != "^$" and ("--- PASS:" not in output or "--- SKIP:" in output):
            raise ValueError("no passed test or unexpected skipped test")

    def validate_profile(path):
        if not path.is_file() or path.stat().st_size == 0:
            raise ValueError(f"missing or empty profile: {path.name}")

    stage("test_validation", validate_child)
    stage("profile_validation", lambda: validate_profile(profile))
    with (out / "merge.stderr").open("wb") as stderr:
        stage("merge", lambda: run("merge", commands[0], stderr=stderr))
    stage("merged_profile_validation", lambda: validate_profile(out / "core.profdata"))
    with (out / "coverage.json").open("wb") as stdout, (out / "export.stderr").open("wb") as stderr:
        stage("export", lambda: run("export", commands[1], stdout=stdout, stderr=stderr))
    stage("export_validation", lambda: validate_export(out / "coverage.json"))
    receipt["coverage_sha256"] = digest(out / "coverage.json")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("binary", "library", "fixture", "llvm-bin", "output"):
        parser.add_argument("--" + name, type=Path, required=True)
    parser.add_argument("--run", required=True, help="Go test pattern; ^$ is the startup control")
    parser.add_argument("--timeout", type=float, default=120)
    args = parser.parse_args()
    if not 0 < args.timeout < float("inf"):
        parser.error("timeout must be finite and positive")
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    receipt = {
        "overall_status": "running", "overall_exit_status": None,
        "stages": {name: {"status": "not_run"} for name in
                   ("child", "test_validation", "profile_validation", "merge",
                    "merged_profile_validation", "export", "export_validation")},
    }

    def save():
        temporary = out / "receipt.json.tmp"
        temporary.write_text(json.dumps(receipt, indent=2) + "\n")
        temporary.replace(out / "receipt.json")

    save()
    try:
        collect(args, out, receipt, save)
    except (Exception, KeyboardInterrupt) as error:
        receipt.update(overall_status="failed", overall_exit_status=1, error=str(error))
    else:
        receipt.update(overall_status="complete", overall_exit_status=0)
    save()
    if receipt["overall_exit_status"]:
        print(f"{receipt['error']}; see {out}", file=sys.stderr)
    else:
        print(out)
    return receipt["overall_exit_status"]


if __name__ == "__main__":
    sys.exit(main())
