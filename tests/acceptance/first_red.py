#!/usr/bin/env python3
"""first_red per assertion: the first run in which each acceptance assertion was seen red.

The record, first_red.jsonl beside this file, holds one line per (scenario, assertion)
pair a RESULT line has shown with pass:false, kept at its earliest sighting. A scenario's
undriven run (TestNonVacuity, an empty store) prints "<id>/undriven"; that red counts for
the scenario's assertion and is marked undriven.

  first_red.py fetch RUN_ID...           every job log of these CI runs (gh api, REST)
  first_red.py add LOG... --where TEXT   a local run's go test -v output
  first_red.py missing                   assertions with no first_red; exit 1 if any

An assertion is a c.Check("<id>", ...) site in this directory's Go sources. A site inside
a scenario's register(Scenario{...}) block belongs to that scenario; a site in a helper
outside every block (shared by several scenarios) is satisfied by a red of that id in any
scenario. build/scripts/check.py fails while any site is missing.
"""
import json
import os
import re
import subprocess
import sys
from datetime import datetime, timezone
from pathlib import Path

HERE = Path(__file__).resolve().parent
RECORD = HERE / "first_red.jsonl"
LINE = re.compile(r"^(?:(\d{4}-\d\d-\d\dT[\d:.]+Z) )?RESULT (\{.*\})\s*$")
# The jobs that run tests/acceptance: server.yml's acceptance and pi, demons.yml's demon.
JOBS = re.compile(r"^(acceptance|pi|demon)\b")


def load(path=RECORD):
    if not path.exists():
        return {}
    rows = (json.loads(l) for l in path.read_text().splitlines() if l.strip())
    return {r["assertion"]: r for r in rows}


def save(rec, path=RECORD):
    tmp = path.with_suffix(".tmp")
    tmp.write_text("".join(json.dumps(rec[k], sort_keys=True) + "\n" for k in sorted(rec)))
    os.replace(tmp, path)


def merge(rec, text, where, at=None):
    """Fold one log's red RESULT lines into rec; returns the keys first seen here."""
    new = []
    for line in text.splitlines():
        m = LINE.match(line.strip())
        if not m:
            continue
        try:
            r = json.loads(m.group(2))
        except json.JSONDecodeError:
            continue
        if r.get("pass", True):
            continue
        sc = r["scenario"]
        undriven = sc.endswith("/undriven")
        key = sc.removesuffix("/undriven") + "/" + r["assertion"]
        when = (m.group(1) or at)[:19] + "Z"
        old = rec.get(key)
        if old and old["at"] <= when:
            continue
        rec[key] = {"assertion": key, "at": when, "where": where, "undriven": undriven,
                    "why": str(r.get("why", ""))[:200]}
        if not old:
            new.append(key)
    return new


def gh(path):
    return subprocess.run(["gh", "api", path], capture_output=True, check=True).stdout


def fetch(rec, run_id):
    run = json.loads(gh(f"repos/{{owner}}/{{repo}}/actions/runs/{run_id}"))
    jobs, page = [], 1
    while True:
        b = json.loads(gh(f"repos/{{owner}}/{{repo}}/actions/runs/{run_id}/jobs?filter=all&per_page=100&page={page}"))
        jobs += b["jobs"]
        if len(jobs) >= b["total_count"] or not b["jobs"]:
            break
        page += 1
    new = []
    for j in (j for j in jobs if JOBS.match(j["name"])):
        try:
            text = gh(f"repos/{{owner}}/{{repo}}/actions/jobs/{j['id']}/logs").decode("utf-8", "replace")
        except subprocess.CalledProcessError as e:
            print(f"{run_id} {j['name']}: no log ({e.stderr.decode().strip()[:80]})", file=sys.stderr)
            continue
        where = f"{run['name']} run {run_id} attempt {j.get('run_attempt', 1)} ({run['head_sha'][:7]}), job {j['id']} {j['name']}"
        new += merge(rec, text, where, j.get("started_at") or run["created_at"])
    return new


def sites():
    """(scenario or '*', assertion id) for every c.Check site in the sources."""
    out = set()
    for p in sorted(HERE.glob("*.go")):
        s = p.read_text()
        blocks = []
        for m in re.finditer(r"register\(Scenario\{", s):
            i, depth = m.end(), 1
            while depth:
                depth += {"{": 1, "}": -1}.get(s[i], 0)
                i += 1
            sid = re.search(r'ID:\s*"(A\d\d)"', s[m.end():i])
            blocks.append((m.start(), i, sid.group(1)))
        for m in re.finditer(r'\.Check\("([^"]+)"', s):
            owner = [b[2] for b in blocks if b[0] <= m.start() < b[1]]
            out.add((owner[0] if owner else "*", m.group(1)))
    return out


def missing(rec=None):
    rec = load() if rec is None else rec
    ids = {k.split("/", 1)[1] for k in rec}
    return sorted(f"{sc}/{a}" for sc, a in sites()
                  if not ((a in ids) if sc == "*" else (f"{sc}/{a}" in rec)))


def main(argv):
    if not argv:
        print(__doc__)
        return 2
    cmd, args = argv[0], argv[1:]
    if cmd == "missing":
        gone = missing()
        for k in gone:
            print(f"no first_red: {k}")
        return 1 if gone else 0
    rec = load()
    if cmd == "fetch":
        new = [k for rid in args for k in fetch(rec, rid)]
    elif cmd == "add" and "--where" in args:
        i = args.index("--where")
        where, logs = args[i + 1], args[:i] + args[i + 2:]
        now = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S")
        new = [k for f in logs for k in merge(rec, Path(f).read_text(errors="replace"), where, now)]
    else:
        print(__doc__)
        return 2
    save(rec)
    for k in new:
        print(f"first red: {k} — {rec[k]['where']}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
