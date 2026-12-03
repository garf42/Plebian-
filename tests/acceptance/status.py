#!/usr/bin/env python3
"""The scenario states a server run shows, and whether README.md's Status table and a
release's notes give each scenario that state (n.proof D49).

  status.py show RUN_ID
      each scenario's state on amd64 and arm64, from the SUMMARY line compare_runs.py
      prints in server.yml's gate jobs "server (amd64)" and "server (arm64)" (gh api, REST);
      exit 1 when either has none (server.yml's status job reads its own run so once both
      gate jobs have succeeded, with the runner's token, as release.yml reads a cited run)
  status.py check README [--run RUN_ID] [--notes release/<tag>.md] [--sha SHA]
      exit 1, one DISAGREE line each, when:
      - the Status table gives a scenario a state (its State cell's first word: pass, fail
        or blocked) other than the run's on either architecture, or more than one row, or
        a run's scenario has no row, or a row names a scenario the run lacks;
      - an architecture's SUMMARY is missing from the run;
      - the Status paragraph cites a server run ("run N (server)", "server run N") other
        than RUN_ID, or none; without --run, RUN_ID is the one it cites;
      - with --notes holding "- Pass:", "- Blocked:" or "- Fail:" lines (at the start of a
        line, a line ending at "\n" alone, read from the file as written (no newline
        translation, a UTF-8 BOM dropped), holding one state word and no other break, the
        state word in any case; ids and ranges,
        "A01–A18, A20", the dash en or hyphen): the same for
        those lines (a scenario on two of them, or twice on one, is a disagreement), and the
        notes must cite RUN_ID too; with --notes, a scenario id (A01…) on any other line is
        refused, one DISAGREE each, so a state written anywhere else ("A15 passes now") is
        never published unread; notes naming none, or a tag message, are not read;
      - with --sha: the run is not a push run of server.yml whose head commit is SHA, or the
        latest attempt of its gate jobs "server (amd64)" and "server (arm64)" did not both
        conclude success (the Release gate red: a test of the proof, or A01–A03, not pass;
        n.proof D53). The rule is exact: the run cited tested the very commit released
        (release.yml, on a release asked through release/next, whose commit carries the
        README and notes), so a state is never carried over from a run of another tree; a
        pull_request run has the PR head as its head commit but tested
        refs/pull/N/merge, another tree.
"""
import json
import re
import subprocess
import sys
import time

ARCHES = ("amd64", "arm64")
STATES = ("pass", "fail", "blocked")
SERVER_RUN = re.compile(r"\brun (\d+) \(server\)|\bserver run (\d+)")
# One state per line: no second state word on it, and no break str.splitlines splits on but a
# CR that ends it (CRLF), so "- Pass: A01, Fail: A15" or "- Pass: A01<U+2028>- Fail: A15" is no
# state line and its ids are refused, never read under the first state (D49).
NOTE_LINE = re.compile(r"- (Pass|Blocked|Fail): ((?:(?!(?:pass|blocked|fail):)[^\r\x0b\x0c\x1c-\x1e\x85\u2028\u2029])*)\r?", re.I)
SCENARIO = re.compile(r"\bA\d\d\b")
ID_RANGE = re.compile(r"\bA(\d\d)(?:\s*[–-]\s*A(\d\d))?")


# A failed GET is tried again as release.yml's downloads are (curl --retry 5: five more tries,
# waiting 1 s and doubling); after the last, it fails for good. sleep None: time.sleep, looked
# up at the call, so a test stands in for it (D60).
RETRIES = 5
# A gh that guards its output (cli/cli pkg/cmd/api: a body that is not JSON and holds terminal
# escape sequences is refused) names this flag in its refusal, and with it copies the body as
# it is. A job's log holds them (the runner echoes each command coloured). A gh without the
# guard does not know the flag, so it is given only to a gh that asks for it, at once and
# with no try spent, and once: a gh that names it again is refused as any other (D79).
ESCAPES = "--allow-escape-sequences"


class GhFailed(SystemExit):
    """A GET gh failed for good, or no gh to run: its reason, gh's stderr on one line. Not
    caught, it ends the command (status.py, first_red.py) with exit 1 and that line on stderr,
    no traceback (D79); fetch catches it for a job's log."""

    def __init__(self, path, reason):
        super().__init__(f"gh api {path} failed: {reason}")
        self.path, self.reason = path, reason


def gh(path, sleep=None):
    cmd, i = ["gh", "api", path], 0
    while True:
        try:
            return subprocess.run(cmd, capture_output=True, check=True).stdout
        except OSError as e:
            raise GhFailed(path, f"{e.strerror}: {cmd[0]}") from None
        except subprocess.CalledProcessError as e:
            if ESCAPES not in cmd and ESCAPES.encode() in (e.stderr or b""):
                cmd.append(ESCAPES)
                continue
            if i == RETRIES:
                raise GhFailed(path, " ".join((e.stderr or b"").decode("utf-8", "replace").split()) or f"exit {e.returncode}") from None
            (sleep or time.sleep)(2 ** i)
            i += 1


def fetch(run_id):
    """The run (its json: head_sha, path, event; and gate: {job name: conclusion} of the
    latest attempt's gate jobs) and {arch: summary or None}; a log that cannot be fetched
    gives None, which compare refuses, and gh's reason is said on stderr (unsaid, a fetch
    GitHub refuses reads as a run that holds no SUMMARY); the run or its jobs page that cannot
    be fetched ends the command with gh's reason (GhFailed)."""
    run = json.loads(gh(f"repos/{{owner}}/{{repo}}/actions/runs/{run_id}"))
    jobs, page = [], 1
    while True:
        b = json.loads(gh(f"repos/{{owner}}/{{repo}}/actions/runs/{run_id}/jobs?filter=latest&per_page=100&page={page}"))
        jobs += b["jobs"]
        if len(jobs) >= b["total_count"] or not b["jobs"]:
            break
        page += 1
    summaries, run["gate"] = {}, {}
    for arch in ARCHES:
        summaries[arch] = None
        for j in (j for j in jobs if j["name"] == f"server ({arch})"):
            run["gate"][j["name"]] = j.get("conclusion")
            try:
                summaries[arch] = summary(gh(f"repos/{{owner}}/{{repo}}/actions/jobs/{j['id']}/logs").decode("utf-8", "replace"))
            except GhFailed as e:
                print(f"{arch}: the log of job {j['id']} could not be fetched: {e.reason}", file=sys.stderr)
    return run, summaries


def summary(log):
    """The scenarios (A01…) of the last SUMMARY line in a gate job's log, or None."""
    found = None
    for line in log.splitlines():
        m = re.search(r"(?:^|\s)SUMMARY (\{.*\})\s*$", line)
        if m:
            found = m.group(1)
    if found is None:
        return None
    return {t[4:]: s for t, s in json.loads(found).items() if re.fullmatch(r"TestA\d\d", t)}


def table(readme):
    """The Status section's text and its rows {scenario: [state cell, ...]}."""
    m = re.search(r"^## Status\n(.*?)(?=^## |\Z)", readme, re.M | re.S)
    sec = m.group(1) if m else ""
    rows = {}
    for line in sec.splitlines():
        r = re.match(r"^\|\s*(A\d\d)\s*\|.*\|\s*([^|]*?)\s*\|\s*$", line)
        if r:
            rows.setdefault(r.group(1), []).append(r.group(2))
    return sec, rows


def lines(notes):
    """The notes' lines, split on "\n" alone (not on a lone CR, U+2028 or the others
    str.splitlines splits on), read by state_lines and outside alike, so a line is a state
    line for both or for neither (D49)."""
    return notes.split("\n")


def state_lines(notes):
    return [m.groups() for m in map(NOTE_LINE.fullmatch, lines(notes)) if m]


def notes_rows(notes):
    rows = {}
    for state, ids in state_lines(notes):
        for a, b in ID_RANGE.findall(ids):
            for n in range(int(a), int(b or a) + 1):
                rows.setdefault(f"A{n:02d}", []).append(state.lower())
    return rows


def outside(notes):
    """A scenario id on a line of the notes that is no state line, one disagreement each (D49)."""
    return [f"{a}: in the notes outside a state line (\"- Pass: \", \"- Blocked: \" or \"- Fail: \"), in {line.strip()!r}"
            for line in lines(notes) if not NOTE_LINE.fullmatch(line) for a in SCENARIO.findall(line)]


def cited(text):
    return {a or b for a, b in SERVER_RUN.findall(text)}


def compare(where, rows, run_id, summaries):
    out = []
    for arch in ARCHES:
        s = summaries.get(arch)
        if s is None:
            out.append(f"server run {run_id} holds no SUMMARY for {arch}")
            continue
        for sc in sorted(set(s) | set(rows)):
            if sc not in s:
                out.append(f"{sc}: in {where}, not in server run {run_id} on {arch}")
            elif sc not in rows:
                out.append(f"{sc}: server run {run_id} shows {s[sc]} on {arch}; no {sc} in {where}")
            elif len(rows[sc]) > 1:
                out.append(f"{sc}: given {len(rows[sc])} states in {where} ({', '.join(map(repr, rows[sc]))})")
            else:
                said = (rows[sc][0].split() or [""])[0].strip(".,;:()").lower()
                if said not in STATES or said != s[sc]:
                    out.append(f"{sc}: {rows[sc][0]!r} in {where}; server run {run_id} shows {s[sc]} on {arch}")
    return out


def disagreements(run_id, summaries, readme, notes=None, run=None, sha=None):
    run_id = str(run_id)
    sec, rows = table(readme)
    out = []
    c = cited(sec)
    if c != {run_id}:
        out.append(f"README.md's Status paragraph cites server run {', '.join(sorted(c)) or 'none'}, not {run_id}")
    out += compare("README.md", rows, run_id, summaries)
    if notes is not None:
        out += outside(notes)
    if notes is not None and state_lines(notes):
        c = cited(notes)
        if c != {run_id}:
            out.append(f"the notes cite server run {', '.join(sorted(c)) or 'none'}, not {run_id}")
        out += compare("the notes", notes_rows(notes), run_id, summaries)
    if sha is not None:
        if run["path"] != ".github/workflows/server.yml":
            out.append(f"run {run_id} is a run of {run['path']}, not of .github/workflows/server.yml")
        if run["event"] != "push":
            out.append(f"server run {run_id} is a {run['event']} run, not a push run of the commit released")
        if run["head_sha"] != sha:
            out.append(f"server run {run_id} tested {run['head_sha']}, not {sha}, the commit released")
        for job in (f"server ({a})" for a in ARCHES):
            c = run.get("gate", {}).get(job)
            if c != "success":
                out.append(f"server run {run_id}'s gate job {job} concluded {c}, not success")
    return out


def main(argv):
    if len(argv) == 2 and argv[0] == "show":
        _, s = fetch(argv[1])
        for arch in ARCHES:
            print(f"{arch}: " + (" ".join(f"{k}={v}" for k, v in sorted(s[arch].items())) if s[arch] else "no SUMMARY"))
        return 0 if all(s[arch] for arch in ARCHES) else 1
    if len(argv) >= 2 and argv[0] == "check" and len(argv) % 2 == 0:
        opts = dict(zip(argv[2::2], argv[3::2]))
        if set(opts) - {"--run", "--notes", "--sha"}:
            sys.exit(__doc__)
        readme = open(argv[1], encoding="utf-8").read()
        notes = open(opts["--notes"], encoding="utf-8-sig", newline="").read() if "--notes" in opts else None
        run_id = opts.get("--run")
        if run_id is None:
            c = cited(table(readme)[0])
            if len(c) != 1:
                print(f"DISAGREE README.md's Status paragraph cites server run {', '.join(sorted(c)) or 'none'}, not one")
                return 1
            run_id = c.pop()
        run, s = fetch(run_id)
        for arch in ARCHES:
            print(f"{arch}: " + (" ".join(f"{k}={v}" for k, v in sorted(s[arch].items())) if s[arch] else "no SUMMARY"))
        bad = disagreements(run_id, s, readme, notes, run, opts.get("--sha"))
        for d in bad:
            print("DISAGREE " + d)
        print(f"status: server run {run_id} ({run['head_sha'][:7]}): " + ("disagrees" if bad else "agrees"))
        return 1 if bad else 0
    sys.exit(__doc__)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
