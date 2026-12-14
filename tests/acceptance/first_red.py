#!/usr/bin/env python3
"""first_red per assertion: the first run in which each acceptance assertion was seen red.

The record, first_red.jsonl beside this file, holds one line per (scenario, assertion,
stamp, undriven) a RESULT line has shown with pass:false, kept at its earliest sighting, so
a red the drive produced (a demon, the run that broke it) is kept beside the undriven one. The stamp is
the hash of the c.Check call's predicate as the run was built from it (stamp.go prints it in
every RESULT line; sites() computes it from the sources here), so a predicate changed under
the same id needs a red of its own; a line with no stamp counts for nothing. A scenario's
undriven run (TestNonVacuity, an empty store) prints "<id>/undriven"; that red counts for
the scenario's assertion and is marked undriven; any other "<id>/<case>" (TestA19StandIn's
"A19/echo") is a drive of that scenario's assertions, and its red counts for them as driven; a prohibition's undriven red is its
positive conjunct's, so only a driven red shows the prohibition itself red. A record carries exactly the fields merge
writes; one with other fields (entered by hand, not read from a run's log) counts for
nothing and check.py names it.

  first_red.py fetch RUN_ID...           every job log of these CI runs (gh api, REST)
  first_red.py add LOG... --where TEXT   a local run's go test -v or flutter test output
  first_red.py missing                   assertions with no first_red; exit 1 if any
  first_red.py undriven-only             assertions whose only reds are undriven (exit 0)
  first_red.py stamps                    every Go site's id and stamp (TestCheckStamps reads it)
  first_red.py sites                     every Go site's scenario ('*' for a helper's), id, stamp, place
  first_red.py dart                      writes app/test/support/seam_stamps.dart

An assertion is a c.Check("<id>", ...) site in this directory's Go sources, or a
check('<scenario>', '<id>', <predicate>, <why>) site in the app's A05, A06 and A27 halves
(app/test/support/seam_scenario.dart, whose RESULT lines take their stamps from
seam_stamps.dart, which `dart` writes and check.py holds current). A Go site inside a
scenario's register(Scenario{...}) block belongs to that scenario; a site in a helper
outside every block (shared by several scenarios) is satisfied by a red of that id and
stamp in any scenario. build/scripts/check.py fails while any site is missing.
"""
import hashlib
import json
import os
import re
import sys
from datetime import datetime, timezone
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from status import GhFailed, gh  # noqa: E402  the one caller of gh api: its retries, the flag a guarding gh wants for a log, gh's reason

HERE = Path(__file__).resolve().parent
RECORD = HERE / "first_red.jsonl"
SEAM = HERE.parent.parent / "app" / "test" / "support" / "seam_scenario.dart"
SEAM_STAMPS = SEAM.with_name("seam_stamps.dart")
# What merge writes for each red, and nothing else.
FIELDS = {"assertion", "stamp", "at", "where", "undriven", "why"}
LINE = re.compile(r"^(?:(\d{4}-\d\d-\d\dT[\d:.]+Z) )?RESULT (\{.*\})\s*$")
# The jobs that run tests/acceptance (server.yml's acceptance and pi, demons.yml's demon)
# and the app's halves (app.yml's app: A05/A06 on the host, A27 on the emulator, A27's
# undriven run on the host).
JOBS = re.compile(r"^(acceptance|pi|demon|app)\b")


def rows(path=RECORD):
    if not path.exists():
        return []
    return [json.loads(l) for l in path.read_text().splitlines() if l.strip()]


def load(path=RECORD):
    """The record's reds, by (scenario/assertion, stamp, undriven): those merge wrote alone."""
    return {(r["assertion"], r["stamp"], r["undriven"]): r for r in rows(path) if set(r) == FIELDS}


def foreign(path=RECORD):
    """Records merge did not write (a field missing or added, as by a hand): they count for
    nothing, and check.py names each (n.proof D28)."""
    return [r for r in rows(path) if set(r) != FIELDS]


def save(rec, path=RECORD):
    tmp = path.with_suffix(".tmp")
    keys = sorted(rec, key=lambda k: (k[0], rec[k]["at"], k[1], k[2]))
    tmp.write_text("".join(json.dumps(rec[k], sort_keys=True) + "\n" for k in keys))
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
        if r.get("pass", True) or not r.get("stamp"):
            continue
        sc, _, how = r["scenario"].partition("/")
        undriven = how == "undriven"
        key = (sc + "/" + r["assertion"], r["stamp"], undriven)
        when = (m.group(1) or at)[:19] + "Z"
        old = rec.get(key)
        if old and old["at"] <= when:
            continue
        rec[key] = {"assertion": key[0], "stamp": key[1], "at": when, "where": where,
                    "undriven": undriven, "why": str(r.get("why", ""))[:200]}
        if not old:
            new.append(key)
    return new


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
        except GhFailed as e:
            print(f"{run_id} {j['name']}: no log ({e.reason[:80]})", file=sys.stderr)
            continue
        where = f"{run['name']} run {run_id} attempt {j.get('run_attempt', 1)} ({run['head_sha'][:7]}), job {j['id']} {j['name']}"
        new += merge(rec, text, where, j.get("started_at") or run["created_at"])
    return new


def call_args(s, i):
    """The argument texts of the call whose "(" is at s[i]: split at its top-level commas,
    skipping Go strings, runes and comments."""
    depth, j, start, out = 0, i, i + 1, []
    while True:
        ch = s[j]
        if ch in "\"'":
            j += 1
            while s[j] != ch:
                j += 2 if s[j] == "\\" else 1
        elif ch == "`":
            j = s.index("`", j + 1)
        elif s.startswith("//", j):
            j = s.index("\n", j)
        elif s.startswith("/*", j):
            j = s.index("*/", j) + 1
        elif ch in "([{":
            depth += 1
        elif ch in ")]}":
            depth -= 1
            if depth == 0:
                return out + [s[start:j]]
        elif ch == "," and depth == 1:
            out.append(s[start:j])
            start = j + 1
        j += 1


def stamp(predicate):
    """stamp.go's Stamp: sha256 of a Check call's predicate (its second argument) less
    spaces, tabs and line breaks."""
    return hashlib.sha256(re.sub(r"[ \t\r\n]", "", predicate).encode()).hexdigest()[:12]


def sites(files=None):
    """(scenario or '*', assertion id, stamp) for every c.Check site in the sources, or in
    files ({name: text})."""
    return {r[:3] for r in placed(files)}


def placed(files=None):
    """sites() with each site's place, file:line:column of its Check (byte column, as Go's
    token.Position and stamp.go's SiteKey count it), so sites whose predicates read alike
    are told apart (n.proof D34)."""
    out = set()
    if files is None:
        files = {p.name: p.read_text() for p in sorted(HERE.glob("*.go"))}
    for name, s in files.items():
        blocks = []
        for m in re.finditer(r"register\(Scenario\{", s):
            i, depth = m.end(), 1
            while depth:
                depth += {"{": 1, "}": -1}.get(s[i], 0)
                i += 1
            sid = re.search(r'ID:\s*"(A\d\d)"', s[m.end():i])
            blocks.append((m.start(), i, sid.group(1)))
        for m in re.finditer(r'\.Check(\()"([^"]+)"', s):
            owner = [b[2] for b in blocks if b[0] <= m.start() < b[1]]
            k = m.start() + 1  # the C of Check
            ls = s.rfind("\n", 0, k) + 1
            at = f"{name}:{s.count(chr(10), 0, k) + 1}:{len(s[ls:k].encode()) + 1}"
            out.add((owner[0] if owner else "*", m.group(2), stamp(call_args(s, m.start(1))[1]), at))
    return out


DART_CHECK = re.compile(r"""\bcheck(\()\s*(['"])(A\d\d)\2,\s*(['"])([a-z0-9_]+)\4,""")


def dart_sites(text=None):
    """(scenario, assertion id, stamp) for every check('<scenario>', '<id>', <predicate>, ...)
    in the app's halves, the stamp computed from the predicate as for a c.Check call."""
    if text is None:
        text = SEAM.read_text() if SEAM.exists() else ""
    return {(m.group(3), m.group(5), stamp(call_args(text, m.start(1))[2])) for m in DART_CHECK.finditer(text)}


def dart_stamps(text=None):
    """seam_stamps.dart as `dart` writes it: each app-half site's stamp, by '<scenario> <id>'."""
    rows = "".join(f"  '{sc} {a}': '{st}',\n" for sc, a, st in sorted(dart_sites(text)))
    return ("// Written by tests/acceptance/first_red.py dart from seam_scenario.dart: each check()'s\n"
            "// stamp, the hash of its predicate as first_red.py computes it.\n"
            "const seamStamps = <String, String>{\n" + rows + "};\n")


def missing(rec=None, driven=False):
    """Sites with no red for their predicate as written; with driven, no red the drive
    produced (an undriven red does not count)."""
    rec = load() if rec is None else rec
    seen = {k[:2] for k in rec if not driven or not k[2]}
    ids = {(k[0].split("/", 1)[1], k[1]) for k in seen}
    return sorted(f"{sc}/{a}@{st}" for sc, a, st in sites() | dart_sites()
                  if not (((a, st) in ids) if sc == "*" else ((f"{sc}/{a}", st) in seen)))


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
    if cmd == "undriven-only":
        gone = set(missing())
        only = [k for k in missing(driven=True) if k not in gone]
        for k in only:
            print(f"undriven only: {k}")
        print(f"{len(only)} of {len(sites() | dart_sites())} sites have no driven red", file=sys.stderr)
        return 0
    if cmd == "stamps":
        for line in sorted({f"{a} {st}" for _, a, st in sites()}):
            print(line)
        return 0
    if cmd == "sites":
        for sc, a, st, at in sorted(placed()):
            print(sc, a, st, at)
        return 0
    if cmd == "dart":
        SEAM_STAMPS.write_text(dart_stamps())
        print(f"wrote {SEAM_STAMPS} ({len(dart_sites())} sites)")
        return 0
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
        print(f"first red: {k[0]}@{k[1]} — {rec[k]['where']}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
