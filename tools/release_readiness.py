"""Validate and report the S7.10 blocked-release assessment.

This is deliberately not a release authorization service or a deployment gate
that can be satisfied by editing JSON. Future approval needs independent evidence
verification and a separately authorized release process.
"""
import argparse
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
GATES = {f"G{i:02}" for i in range(1, 13)}
FIELDS = {"id", "title", "status", "reference", "gap", "required_evidence",
          "depends_on", "owner_role"}


def no_duplicates(pairs):
    out = {}
    for key, value in pairs:
        if key in out:
            raise ValueError("duplicate JSON key")
        out[key] = value
    return out


def load(path):
    with path.open("rb") as f:
        raw = f.read(65537)
    if len(raw) > 65536:
        raise ValueError("assessment too large")
    return json.loads(raw.decode("utf-8"), object_pairs_hook=no_duplicates)


def validate(data, root=ROOT):
    if not isinstance(data, dict) or set(data) != {
        "schema_version", "assessment", "baseline", "gates", "release_decision",
        "deployment_authorized"
    }:
        raise ValueError("invalid assessment fields")
    if type(data["schema_version"]) is not int or data["schema_version"] != 1 or data["assessment"] != "S7.10":
        raise ValueError("unknown assessment version")
    if data["release_decision"] != "blocked" or data["deployment_authorized"] is not False:
        raise ValueError("S7.10 cannot authorize production")
    baseline = data["baseline"]
    if not isinstance(baseline, dict) or set(baseline) != {"commit", "run_id", "scope", "conclusion"}:
        raise ValueError("invalid baseline")
    if (baseline["commit"] != "c6495dc02077c000c4234d60c718901c50f5209a"
            or type(baseline["run_id"]) is not int or baseline["run_id"] != 47627855160
            or baseline["scope"] != "disposable_lab" or baseline["conclusion"] != "success"):
        raise ValueError("baseline differs from reviewed evidence")
    gates = data["gates"]
    if not isinstance(gates, list) or len(gates) != len(GATES):
        raise ValueError("incomplete gate list")
    by_id = {}
    for gate in gates:
        if not isinstance(gate, dict) or set(gate) != FIELDS:
            raise ValueError("invalid gate fields")
        gid = gate["id"]
        if not isinstance(gid, str) or gid not in GATES or gid in by_id:
            raise ValueError("missing, unknown or duplicate gate")
        if gate["status"] not in ("open", "partial_lab"):
            raise ValueError("production clearance not supported by this assessment")
        for field in ("title", "gap", "required_evidence", "owner_role"):
            v = gate[field]
            if not isinstance(v, str) or not v.strip() or len(v) > 1024:
                raise ValueError("missing or oversized gate detail")
        ref = gate["reference"]
        if not isinstance(ref, str) or not re.fullmatch(r"docs/S7_[1-9]_[A-Z0-9_]+\.md", ref):
            raise ValueError("invalid evidence reference")
        p = root / ref
        if not p.is_file() or p.is_symlink() or not p.resolve().is_relative_to(root.resolve()):
            raise ValueError("missing local evidence reference")
        deps = gate["depends_on"]
        if not isinstance(deps, list) or any(not isinstance(d, str) or d not in GATES or d == gid for d in deps) or len(set(deps)) != len(deps):
            raise ValueError("invalid gate dependency")
        by_id[gid] = gate
    if set(by_id) != GATES:
        raise ValueError("incomplete gate list")
    visiting, visited = set(), set()
    def visit(gid):
        if gid in visiting:
            raise ValueError("cyclic gate dependency")
        if gid in visited:
            return
        visiting.add(gid)
        for dep in by_id[gid]["depends_on"]:
            visit(dep)
        visiting.remove(gid)
        visited.add(gid)
    for gid in sorted(by_id):
        visit(gid)
    return {
        "assessment": "S7.10",
        "baseline": baseline,
        "total_gates": len(gates),
        "partial_lab_gates": sum(g["status"] == "partial_lab" for g in gates),
        "open_gates": sum(g["status"] == "open" for g in gates),
        "production_cleared": 0,
        "blocking_gates": sorted(by_id),
        "release_decision": "blocked",
        "deployment_authorized": False,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--require-production", action="store_true",
                        help="fail closed: this assessment never authorizes deployment")
    args = parser.parse_args()
    try:
        result = validate(load(ROOT / "docs/release_readiness.json"))
    except (OSError, ValueError, TypeError, RecursionError) as exc:
        print("Invalid release assessment: " + type(exc).__name__, file=sys.stderr)
        return 2
    print(json.dumps(result, sort_keys=True))
    return 3 if args.require_production else 0


if __name__ == "__main__":
    sys.exit(main())
