#!/usr/bin/env python3
"""Check archived inconclusive results. Never execute upstream programs."""

import hashlib
import json
from pathlib import Path
import subprocess as sp
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def verify(tool, work, case, stage):
    url = f"https://github.com/{case['repo']}/blob/{case[stage]}/{case['path']}"
    source = sp.check_output(["git", "show", f"{case[stage]}:{case['path']}"], cwd=work)
    if hashlib.sha256(source).hexdigest() != case[stage + "_sha256"]:
        raise RuntimeError(f"source mismatch for {url}")
    filename = work / Path(case["path"]).name
    filename.write_bytes(source)
    # These cases must stop during source inspection. Supplying an empty
    # listing avoids an implicit package build if that behavior changes.
    proc = sp.run([tool, "check", "-json", "-func", case["fn"], "-slice", case["slice"],
                   "-asm", work / "empty.s", filename], capture_output=True, text=True)
    expected = {"status": "inconclusive", "reason": case["reason"]}
    if proc.returncode != 2 or json.loads(proc.stdout) != expected:
        raise RuntimeError(f"{url} changed verdict: {proc.stdout} {proc.stderr}")


def main():
    cases = json.loads((ROOT / "docs" / "coverage.json").read_text())
    with tempfile.TemporaryDirectory(prefix="untorn-coverage-") as tmp:
        work = Path(tmp)
        tool = work / "untorn"
        sp.run(["go", "build", "-o", tool, "./cmd/untorn"], cwd=ROOT, check=True)
        for case in cases:
            checkout = work / case["after"]
            sp.run(["git", "init", "-q", checkout], check=True)
            sp.run(["git", "remote", "add", "origin", f"https://github.com/{case['repo']}.git"],
                   cwd=checkout, check=True)
            sp.run(["git", "fetch", "--quiet", "--no-tags", "--filter=blob:none",
                    "--depth=2", "origin", case["after"]], cwd=checkout, check=True)
            parent = sp.check_output(["git", "rev-parse", "FETCH_HEAD^"], cwd=checkout, text=True)
            if parent.strip() != case["before"]:
                raise RuntimeError(f"parent changed for {case['repo']}")
            (checkout / "empty.s").touch()
            for stage in ("before", "after"):
                verify(tool, checkout, case, stage)
            print(case["repo"], "inconclusive on both revisions")
    print(f"Matched {2 * len(cases)} recorded source diagnostics")


if __name__ == "__main__":
    main()
