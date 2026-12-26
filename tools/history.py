#!/usr/bin/env python3
"""Replay published Go collector fixes using their exact parent and fix commits."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess as sp
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
CASES = {
    "parallel": dict(
        repo="Pushwoosh/parallel",
        parent="ef556d233ed97eae1efc1c0d11dda73b8c5158c5",
        fix="57a5c4b2e9f305f9e1b4ca50c8e7c80360082b18",
        source="execute.go", target=".", toolchain="go1.27.5",
        functions=["Execute", "ExecuteOpts"], variable="errs", budget=5,
        test="execute_test.go", pattern="^Test_Execute(Opts)?_CollectsErrorsConcurrently$",
    ),
    "exporter": dict(
        repo="githubexporter/github-exporter",
        parent="156a1595ee07312e8f8b39a1422234d9ee2174d3",
        fix="8356ea9dbcb79633083f1c6a810cf192c7a75bc8",
        source="exporter/prometheus.go", target="./exporter", toolchain="go1.27.5",
        functions=["getRepoMetrics", "getUserMetrics", "getOrgMetrics"],
        variable="data", budget=5, test="exporter/concurrency_test.go",
        pattern="^TestFetchersWithConcurrency$",
    ),
    "bcc": dict(
        repo="bcc-code/bcc-media-platform",
        parent="be7f72a845d3de3764d19ad400f71d7dea93d94d",
        fix="5674a9874398fba1f990dd9c4679669d804a1d3b",
        source="backend/asset/copy-objects.go", target="./backend/asset", toolchain="go1.27.5",
        functions=["copyObjects"], variable="copyErrors", budget=5,
    ),
    "tsgolint": dict(
        repo="oxc-project/tsgolint",
        parent="6a2d58ac52808d0c9f863e8e024eae2f4b600e76",
        fix="103630501943cc845885844b3bf09241ee73a1ea",
        source="internal/linter/linter.go", target="./internal/linter", toolchain="go1.25.5",
        functions=["RunLinterOnProgram"], variable="flatQueue", budget=4,
        callback="ForEachCheckerParallel",
    ),
}
TYPESCRIPT = "2437fa43e85103d2a18e8e41e1a2a994d0708ccf"


def run(cwd, *args, **kw):
    return sp.run(args, cwd=cwd, check=True, text=True, **kw)


def git(cwd, *args):
    return run(cwd, "git", *args, stdout=sp.PIPE).stdout.strip()


def fetch(path, repo, commit, depth):
    path.mkdir()
    git(path, "init", "-q")
    git(path, "fetch", "-q", "--no-tags", f"--depth={depth}",
        f"https://github.com/{repo}.git", commit)


def prepare(work, name, case):
    bare = work / name
    fetch(bare, case["repo"], case["fix"], 2)
    if git(bare, "rev-parse", "FETCH_HEAD^") != case["parent"]:
        raise RuntimeError(f"unexpected parent of {case['fix']}")
    if name == "tsgolint":
        ts = work / "typescript"
        fetch(ts, "microsoft/typescript-go", TYPESCRIPT, 1)
    for stage, key in [("old", "parent"), ("new", "fix")]:
        tree = work / f"{name}-{stage}"
        git(bare, "worktree", "add", "-q", "--detach", tree, case[key])
        if name == "tsgolint":
            # The pinned project's 'just init' steps, without creating commits.
            sub = tree / "typescript-go"
            if git(tree, "rev-parse", "HEAD:typescript-go") != TYPESCRIPT:
                raise RuntimeError("unexpected TypeScript dependency")
            git(ts, "worktree", "add", "-q", "--detach", sub, TYPESCRIPT)
            git(sub, "apply", *sorted((tree / "patches").glob("*.patch")))
            dest = tree / "internal/collections"
            dest.mkdir(exist_ok=True)
            for src in (sub / "internal/collections").rglob("*"):
                if src.is_file() and not src.name.endswith("_test.go"):
                    shutil.copyfile(src, dest / src.name)


def runtime_test(work, name, stage, case, env):
    tree = work / f"{name}-{stage}"
    opts = []
    if stage == "old":
        new = work / f"{name}-new" / case["test"]
        overlay = work / f"{name}-tests.json"
        overlay.write_text(json.dumps({"Replace": {str(tree / case["test"]): str(new)}}))
        opts.append(f"-overlay={overlay}")
    cmd = ["go", "test", "-race", "-v", "-count=1", "-run", case["pattern"], *opts, case["target"]]
    result = sp.run(cmd, cwd=tree, env={**env, "GOMAXPROCS": "4"},
                    text=True, stdout=sp.PIPE, stderr=sp.STDOUT)
    log = result.stdout
    print(log, file=sys.stderr)
    if "=== RUN" not in log:
        raise RuntimeError(f"{name} {stage}: test did not run")
    if stage == "new" and (result.returncode or "WARNING: DATA RACE" in log):
        raise RuntimeError(f"{name}: fixed revision failed")
    if stage == "old" and (result.returncode == 0 or "WARNING: DATA RACE" not in log):
        raise RuntimeError(f"{name}: parent race not observed in this run")


def replay(work, name, case, race):
    env = {**os.environ, "GOTOOLCHAIN": case["toolchain"], "GOARCH": "amd64"}
    tool = work / ("untorn-" + case["toolchain"])
    if not tool.exists():
        run(ROOT, "go", "build", "-o", tool, "./cmd/untorn", env=env)
    rows = []
    for stage, key in [("old", "parent"), ("new", "fix")]:
        tree = work / f"{name}-{stage}"
        source = tree / case["source"]
        if git(tree, "rev-parse", "HEAD") != case[key]:
            raise RuntimeError(f"{name} {stage}: unexpected revision")
        git(tree, "diff", "--exit-code", "HEAD", "--", case["source"])
        listing = work / f"{name}-{stage}.s"
        with listing.open("w") as stream:
            try:
                run(tree, "go", "build", "-trimpath", "-mod=readonly", "-buildvcs=false", "-gcflags=-S",
                    "-o", os.devnull, case["target"], stderr=stream, env=env)
            except sp.CalledProcessError:
                print(listing.read_text()[:2500], file=sys.stderr)
                raise
        for function in case["functions"]:
            cmd = [tool, "check", "-json", "-func", function, "-slice", case["variable"],
                   "-asm", listing, "-appends", str(case["budget"])]
            if "callback" in case:
                cmd.extend(["-callback", case["callback"]])
            proc = sp.run([*cmd, source], text=True, stdout=sp.PIPE, env=env)
            report = json.loads(proc.stdout)
            expected = "unguarded" if stage == "old" else "guarded"
            if proc.returncode != int(stage == "old") or report["status"] != expected:
                raise RuntimeError(f"{name} {stage}: {report}")
            example = report.get("conditional_size_example")
            if bool(example) != (stage == "old" and case["budget"] == 5):
                raise RuntimeError(f"unexpected model result for {name} {stage}: {report}")
            if example:
                costs = example["minimum_changes"]
                if [costs[k]["changes"] for k in ("emitted", "restored")] != [1, 2]:
                    raise RuntimeError(f"unexpected comparison: {costs}")
            rows.append(dict(repository=case["repo"], revision=case[key], stage=key,
                             file=case["source"], toolchain=case["toolchain"],
                             source_sha256=hashlib.sha256(source.read_bytes()).hexdigest(),
                             report=report))
            print(name, key, function, report["status"], file=sys.stderr)
        if race and "test" in case:
            runtime_test(work, name, stage, case, env)
    return rows


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project", choices=CASES, action="append", help="limit the replay to one or more projects")
    parser.add_argument("--race", action="store_true", help="also execute the upstream tests for parallel and exporter")
    args = parser.parse_args()
    rows = []
    with tempfile.TemporaryDirectory(prefix="untorn-") as tmp:
        work = Path(tmp).resolve()
        for name in dict.fromkeys(args.project or CASES):
            case = CASES[name]
            prepare(work, name, case)
            rows.extend(replay(work, name, case, args.race))
    print(json.dumps(rows, indent=2))


if __name__ == "__main__":
    main()
