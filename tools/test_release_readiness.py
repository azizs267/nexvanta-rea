import copy
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from release_readiness import ROOT, load, validate


class ReadinessTests(unittest.TestCase):
    def setUp(self):
        self.data = load(ROOT / "docs/release_readiness.json")

    def test_reviewed_assessment(self):
        result = validate(self.data)
        self.assertEqual(result["total_gates"], 12)
        self.assertEqual(result["partial_lab_gates"], 9)
        self.assertEqual(result["open_gates"], 3)
        self.assertEqual(result["production_cleared"], 0)
        self.assertFalse(result["deployment_authorized"])

    def test_fail_closed(self):
        changes = [
            lambda d: d.update(deployment_authorized=True),
            lambda d: d.update(release_decision="approved"),
            lambda d: d["baseline"].update(scope="production"),
            lambda d: d["baseline"].update(run_id=1),
            lambda d: d["gates"].pop(),
            lambda d: d["gates"][0].update(status="passed"),
            lambda d: d["gates"][0].update(id="G02"),
            lambda d: d["gates"][0].update(depends_on=["G02"]),
            lambda d: d["gates"][0].update(reference="../../secret"),
            lambda d: d["gates"][0].update(reference="docs/S7_6_MISSING.md"),
            lambda d: d["gates"][0].update(required_evidence=""),
        ]
        for change in changes:
            with self.subTest(change=change):
                d = copy.deepcopy(self.data)
                change(d)
                with self.assertRaises(ValueError):
                    validate(d)

    def test_duplicate_keys(self):
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "test.json"
            p.write_text('{"schema_version": 1, "schema_version": 2}')
            with self.assertRaises(ValueError):
                load(p)

    def test_cli_production_denial(self):
        cmd = [sys.executable, str(ROOT / "tools/release_readiness.py")]
        p = subprocess.run(cmd, capture_output=True, text=True, check=True)
        self.assertFalse(json.loads(p.stdout)["deployment_authorized"])
        p = subprocess.run(cmd + ["--require-production"], capture_output=True, text=True)
        self.assertEqual(p.returncode, 3)
        self.assertFalse(json.loads(p.stdout)["deployment_authorized"])


if __name__ == "__main__":
    unittest.main()
