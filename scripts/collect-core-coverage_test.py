#!/usr/bin/env python3
"""Deterministic CLI tests; no Go, Swift, or LLVM installation required."""

import copy
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


COLLECTOR = Path(__file__).with_name("collect-core-coverage.py")
EXPORT = {
    "type": "llvm.coverage.json.export",
    "version": "2.0.1",
    "data": [{
        "files": [{"filename": "core.swift", "segments": [[1, 1, 0, True, True, False]],
                   "summary": {"regions": {"count": 1, "covered": 0}}}],
        "functions": [{"name": "$s4core4testyyF", "count": 0, "filenames": ["core.swift"],
                       "regions": [[1, 1, 2, 1, 0, 0, 0, 0]]}],
        "totals": {name: {"count": 1, "covered": 0} for name in ("functions", "lines", "regions")},
    }],
}
FAKE_TOOL = '''
import json
import os
from pathlib import Path
import sys

config = json.loads(Path(__file__).with_name("config.json").read_text())
name = Path(__file__).name
with Path(__file__).with_name("calls").open("a") as f:
    f.write(name + "\\n")
if name == "child":
    if config.get("profile", True):
        Path(os.environ["SWIFTGO_CORE_PROFILE"]).write_text(config.get("profile_text", "raw"))
    print(config.get("test_output", "--- PASS: TestCore (0.00s)"))
    sys.exit(config.get("child_status", 0))
if name == "llvm-profdata":
    if config.get("merge_status", 0) == 0 and config.get("merged_profile", True):
        Path(sys.argv[sys.argv.index("-o") + 1]).write_text("merged")
    sys.exit(config.get("merge_status", 0))
sys.stdout.write(config["export"])
sys.exit(config.get("export_status", 0))
'''


class CollectorTest(unittest.TestCase):
    def setUp(self):
        work = Path.home() / "tmp"
        work.mkdir(exist_ok=True)
        self.temp = tempfile.TemporaryDirectory(prefix="collector-test-", dir=work)
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.attempt = 0
        for name in ("child", "llvm-profdata", "llvm-cov"):
            path = self.root / name
            path.write_text("#!" + sys.executable + "\n" + FAKE_TOOL)
            path.chmod(0o755)
        for name in ("library", "fixture"):
            (self.root / name).write_text(name)

    def collect(self, config=None, pattern="TestCore"):
        settings = {"export": json.dumps(EXPORT)}
        settings.update(config or {})
        (self.root / "config.json").write_text(json.dumps(settings))
        self.attempt += 1
        out = self.root / f"output-{self.attempt}"
        self.out = out
        (self.root / "calls").write_text("")
        env = os.environ.copy()
        for name in ("DYLD_INSERT_LIBRARIES", "DYLD_FRAMEWORK_PATH"):
            env.pop(name, None)
        result = subprocess.run([
            sys.executable, str(COLLECTOR), "--binary", str(self.root / "child"),
            "--library", str(self.root / "library"), "--fixture", str(self.root / "fixture"),
            "--llvm-bin", str(self.root), "--output", str(out), "--run", pattern,
        ], env=env, capture_output=True, text=True, timeout=10)
        receipt = json.loads((out / "receipt.json").read_text())
        self.assertEqual(result.returncode, receipt["overall_exit_status"], result.stderr)
        self.assertEqual(receipt["overall_status"], "failed" if result.returncode else "complete")
        self.assertNotIn("running", [s["status"] for s in receipt["stages"].values()])
        self.assertFalse((out / "receipt.json.tmp").exists())
        return result, receipt

    def test_success(self):
        result, receipt = self.collect()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(receipt["exit_status"], 0)
        for stage in receipt["stages"].values():
            self.assertEqual(stage["status"], "complete")
        for name in ("child", "merge", "export"):
            self.assertEqual(receipt["stages"][name]["exit_status"], 0)
        self.assertEqual(receipt["coverage_sha256"], hashlib.sha256(
            (self.out / "coverage.json").read_bytes()).hexdigest())

    def test_startup_control(self):
        result, _ = self.collect({"test_output": "PASS"}, pattern="^$")
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_failures(self):
        cases = [
            ("child", {"child_status": 7}, "child", ["child"]),
            ("no passed test", {"test_output": "PASS"}, "test_validation", ["child"]),
            ("skipped", {"test_output": "--- PASS: TestCore\n--- SKIP: TestOther"}, "test_validation", ["child"]),
            ("missing profile", {"profile": False}, "profile_validation", ["child"]),
            ("empty profile", {"profile_text": ""}, "profile_validation", ["child"]),
            ("merge", {"merge_status": 8}, "merge", ["child", "llvm-profdata"]),
            ("missing merged profile", {"merged_profile": False}, "merged_profile_validation", ["child", "llvm-profdata"]),
            ("export", {"export_status": 9}, "export", ["child", "llvm-profdata", "llvm-cov"]),
        ]
        for name, config, failed, calls in cases:
            with self.subTest(name=name):
                result, receipt = self.collect(config)
                self.assertEqual(result.returncode, 1)
                self.assertEqual(receipt["exit_status"], config.get("child_status", 0))
                self.assertEqual(receipt["stages"][failed]["status"], "failed")
                self.assertEqual((self.root / "calls").read_text().splitlines(), calls)
                if failed in ("child", "merge", "export"):
                    self.assertEqual(receipt["stages"][failed]["exit_status"],
                                     config[failed + "_status"])

    def test_setup_failure(self):
        (self.root / "library").unlink()
        result, receipt = self.collect()
        self.assertEqual(result.returncode, 1)
        self.assertNotIn("exit_status", receipt)
        for stage in receipt["stages"].values():
            self.assertEqual(stage["status"], "not_run")

    def test_invalid_export(self):
        malformed = ["", "{", "null", "{}", json.dumps({**EXPORT, "data": []})]
        for field in ("files", "functions", "totals"):
            value = copy.deepcopy(EXPORT)
            del value["data"][0][field]
            malformed.append(json.dumps(value))
        for field in ("files", "functions"):
            value = copy.deepcopy(EXPORT)
            value["data"][0][field] = []
            malformed.append(json.dumps(value))
        for field in ("segments", "summary"):
            value = copy.deepcopy(EXPORT)
            del value["data"][0]["files"][0][field]
            malformed.append(json.dumps(value))
        value = copy.deepcopy(EXPORT)
        value["data"][0]["functions"][0]["regions"] = [[1]]
        malformed.append(json.dumps(value))
        for export in malformed:
            with self.subTest(export=export):
                result, receipt = self.collect({"export": export})
                self.assertEqual(result.returncode, 1)
                self.assertEqual(receipt["exit_status"], 0)
                self.assertEqual(receipt["stages"]["export"]["exit_status"], 0)
                self.assertEqual(receipt["stages"]["export_validation"]["status"], "failed")
                self.assertNotIn("coverage_sha256", receipt)


if __name__ == "__main__":
    unittest.main()
