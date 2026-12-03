#!/usr/bin/env python3
"""release.yml's first step (id: w), its run: body taken from the file and run by bash -e as
the runner runs it, in a repository made for the test with a gh that knows no release:
an ask through release/next names its tag and commit; an ask whose commit changes, adds or
removes a file under .github/workflows against the commit to release is refused there, before
anything is built, since GitHub refuses that run's token the tag at publish (n.proof D73);
a pushed tag names itself."""
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

TEXT = (Path(__file__).resolve().parents[2] / ".github" / "workflows" / "release.yml").read_text()
STEP = re.search(r"^      - id: w\n(?:        .*\n)*?        run: \|\n((?:          .*\n|\n)+)", TEXT, re.M)
if not STEP:
    sys.exit("test_release_ask.py: release.yml has no step `- id: w` with a run: body")
RUN = "".join(line[10:] or "\n" for line in STEP.group(1).splitlines(keepends=True))
TAG = "v9.9.9"


def git(d, *args):
    return subprocess.run(["git", "-C", d, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", *args],
                          check=True, capture_output=True, text=True).stdout.strip()


def ask(workflow, ref_type="branch"):
    """The step's exit code, its output and what it wrote to GITHUB_OUTPUT, for an asking commit
    that leaves the workflow files alone (None) or does workflow(repo) to them; ref_type tag:
    the push of TAG at the commit to release."""
    with tempfile.TemporaryDirectory() as d:
        repo, bin_ = Path(d) / "repo", Path(d) / "bin"
        for p, body in ((repo / "server" / "browser" / "bundle" / "build.sh", "#!/bin/sh\n"), (repo / ".github" / "workflows" / "a.yml", "on: push\n"),
                        (repo / ".github" / "workflows" / "b.yml", "on: push\n"), (bin_ / "gh", "#!/bin/sh\nexit 1\n")):
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_text(body)
        (bin_ / "gh").chmod(0o755)
        git(d, "init", "-q", str(repo))
        git(repo, "add", "-A")
        git(repo, "commit", "-q", "-m", "to release")
        sha = git(repo, "rev-parse", "HEAD")
        (repo / "release").mkdir()
        (repo / "release" / "next").write_text(f"{TAG} {sha}\n")
        (repo / "README.md").write_text("status\n")
        if workflow:
            workflow(repo / ".github" / "workflows")
        git(repo, "add", "-A")
        git(repo, "commit", "-q", "-m", "ask")
        head = git(repo, "rev-parse", "HEAD")
        out = Path(d) / "out"
        out.write_text("")
        env = dict(os.environ, PATH=f"{bin_}{os.pathsep}{os.environ['PATH']}", GITHUB_OUTPUT=str(out), GITHUB_REF_TYPE=ref_type,
                   GITHUB_REF_NAME=TAG if ref_type == "tag" else "main", GITHUB_SHA=sha if ref_type == "tag" else head)
        if ref_type == "tag":
            git(repo, "checkout", "-q", sha)
        r = subprocess.run(["bash", "-e", "-c", RUN], cwd=repo, env=env, capture_output=True, text=True)
        return r.returncode, r.stdout + r.stderr, out.read_text(), sha


fails = []
for name, workflow, ref_type, refused in (
        ("an ask whose commit leaves the workflow files alone", None, "branch", False),
        ("a pushed tag", None, "tag", False),
        ("an ask whose commit changes a workflow file", lambda w: (w / "a.yml").write_text("on: pull_request\n"), "branch", True),
        ("an ask whose commit adds a workflow file", lambda w: (w / "c.yml").write_text("on: push\n"), "branch", True),
        ("an ask whose commit removes a workflow file", lambda w: (w / "b.yml").unlink(), "branch", True)):
    code, said, wrote, sha = ask(workflow, ref_type)
    if refused and (code != 1 or "changes .github/workflows" not in said or "tag=" in wrote):
        fails.append(f"{name}: wanted exit 1 saying it changes .github/workflows and no tag written, got exit {code}: {said.strip()!r}, wrote {wrote!r}")
    if not refused and (code != 0 or wrote != f"tag={TAG}\nsha={sha}\n"):
        fails.append(f"{name}: wanted exit 0 writing tag={TAG} and sha={sha}, got exit {code}: {said.strip()!r}, wrote {wrote!r}")
if fails:
    sys.exit("test_release_ask.py: " + "\n".join(fails))
print("ok: an ask whose commit changes the workflow files against the commit to release is refused before anything is built")
