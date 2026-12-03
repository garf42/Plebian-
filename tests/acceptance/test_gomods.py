#!/usr/bin/env python3
"""tests/gomods.sh, run as the jobs run it, with a go and a sleep made for the test on PATH
(n.proof D85): each directory's modules are fetched by `go list -deps -test ./...` in that
directory; a fetch that fails is tried again, five more tries, waiting 1 s and doubling, the
count starting anew for each directory; after the last it exits 1 and fetches no directory
after it. Run: python3 -I tests/acceptance/test_gomods.py"""
import os
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPT = Path(__file__).resolve().parents[1] / "gomods.sh"
# go: says where it ran and with what, and fails while the directory's file holds a count above 0
GO = """#!/bin/sh
echo "go $PWD $*" >> "$LOG"
n=$(cat "$PWD/fails" 2>/dev/null || echo 0)
[ "$n" -gt 0 ] || exit 0
echo $((n - 1)) > "$PWD/fails"
exit 1
"""
SLEEP = '#!/bin/sh\necho "sleep $*" >> "$LOG"\n'
WAITS = [1, 2, 4, 8, 16]


def run(fails):
    """The script's exit code and what it ran, for directories whose fetch fails fails[i] times."""
    with tempfile.TemporaryDirectory() as d:
        d = Path(d).resolve()
        (d / "bin").mkdir()
        for name, body in (("go", GO), ("sleep", SLEEP)):
            (d / "bin" / name).write_text(body)
            (d / "bin" / name).chmod(0o755)
        dirs = []
        for i, n in enumerate(fails):
            (d / f"m{i}").mkdir()
            (d / f"m{i}" / "fails").write_text(str(n))
            dirs.append(f"m{i}")
        log = d / "log"
        log.write_text("")
        env = dict(os.environ, PATH=f"{d / 'bin'}{os.pathsep}{os.environ['PATH']}", LOG=str(log))
        try:
            code = subprocess.run(["bash", str(SCRIPT), *dirs], cwd=d, env=env, capture_output=True, timeout=20).returncode
        except subprocess.TimeoutExpired:
            code = "no end in 20 s"
        return code, log.read_text().replace(str(d) + "/", "").splitlines()


def want(fails):
    """Exit code and lines for those failures: a directory is tried until it passes or its
    sixth try fails, a wait before every try but the first; the first that fails for good ends it."""
    lines = []
    for i, n in enumerate(fails):
        for t in range(min(n, len(WAITS)) + 1):
            lines.append(f"go m{i} list -deps -test ./...")
            if t < n and t < len(WAITS):
                lines.append(f"sleep {WAITS[t]}")
        if n > len(WAITS):
            return 1, lines
    return 0, lines


bad = []
for fails in ([0], [1], [5], [6], [9], [0, 0], [2, 0], [5, 5], [3, 6, 0], [6, 0]):
    got = run(fails)
    if got != want(fails):
        bad.append(f"fetches failing {fails} times: wanted exit {want(fails)[0]} and {want(fails)[1]}, got exit {got[0]} and {got[1]}")
if bad:
    sys.exit("test_gomods.py: " + "\n".join(bad))
print("ok: a module fetch that fails is tried five more times, waiting 1 s and doubling, each directory anew; after the last the script fails")
