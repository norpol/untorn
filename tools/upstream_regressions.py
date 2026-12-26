#!/usr/bin/env python3
"""Run three published upstream regression tests at their fix and parent."""

import json
import os
from pathlib import Path
import subprocess as sp
import tempfile

CASES = (
    ("gokrazy/tools", "17133989044e6a8b65f6933e0abdaf5185051089",
     "ef964f3028c4ee366fd3c353e873c6148783c8fc", "./internal/gok",
     "TestStreamLogConcurrentCancel", [1], "internal/gok/logs_test.go"),
    ("fluxcd/flux-mirror", "32ef496d174322e32139cd9832c6d2d5849cf8e4",
     "60257b5ea896df4c5776ed6b9687abae3c8da3c7", "./internal/sync",
     "TestRunner_EntriesAreSequential", [1], None),
    ("Vishwas-hub/airom", "c528a5f2694667f1a088786871e1ebb330bf8388",
     "88756646b3a0cf07de5c19189c407b801327074f", "./internal/source/gitsource",
     "TestLocalPathDelegation", [1, 10], None),
)


def run(repo, parent, fix, target, test, counts, overlay):
    with tempfile.TemporaryDirectory(prefix="published-go-test-") as tmp:
        base = Path(tmp).resolve()
        source = base / "repo"
        sp.run(["git", "init", "-q", source], check=True)

        def git(*args):
            return sp.check_output(["git", *args], cwd=source, text=True).strip()

        git("fetch", "-q", "--no-tags", "--depth=2", f"https://github.com/{repo}.git", fix)
        if git("rev-parse", "FETCH_HEAD^") != parent:
            raise RuntimeError(f"parent mismatch for {repo}")
        git("worktree", "add", "--quiet", "--detach", base / "before", parent)
        git("worktree", "add", "--quiet", "--detach", base / "after", fix)
        for stage in ("before", "after"):
            wd = base / stage
            args = []
            if overlay and stage == "before":
                mapping = base / "overlay.json"
                mapping.write_text(json.dumps({
                    "Replace": {str(wd / overlay): str(base / "after" / overlay)}
                }))
                args.append("-overlay=" + str(mapping))
            for n in counts:
                cmd = ["go", "test", "-mod=readonly", "-v", "-race", f"-count={n}",
                       "-run", f"^{test}$", *args, target]
                if not overlay:
                    cmd.insert(2, "-trimpath")
                env = {**os.environ, "GOMAXPROCS": "4", "GOWORK": "off", "GOTOOLCHAIN": "local"}
                proc = sp.run(cmd, cwd=wd, text=True, stdout=sp.PIPE, stderr=sp.STDOUT, env=env)
                log = proc.stdout
                race = "WARNING: DATA RACE" in log
                if log.count("=== RUN   " + test) != n or "--- SKIP:" in log:
                    raise RuntimeError(f"incomplete {repo} test run\n{log[-1800:]}")
                if proc.returncode and (stage == "after" or not race):
                    raise RuntimeError(log[-2500:])
                print(repo, stage, test, "runs", n, "race reported" if race else "passed", flush=True)


if __name__ == "__main__":
    for case in CASES:
        run(*case)
