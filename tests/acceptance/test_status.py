#!/usr/bin/env python3
"""D49 (n.proof): the Status table or a release's notes never give a scenario a state the
cited server run does not show, and the notes name a scenario on a state line alone. D53: a
run whose gate jobs did not both conclude success is never cited for a release; a transient gh
failure is tried again, waiting through time.sleep (D60), a lasting one fails closed. Run: python3 -I tests/acceptance/test_status.py"""
import contextlib
import io
import json
import os
import signal
import subprocess
import sys
import tempfile
import types
from pathlib import Path

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import status  # noqa: E402

RUN = "47031998770"
SHA = "4f018ff6d39c32191d22d14bb586d5e1a3b190a7"
# The gate jobs' SUMMARY in server run 47031998770 (v0.0.5), A15 red on both architectures.
V005 = {f"A{n:02d}": "pass" for n in range(1, 21)} | {"A15": "fail", "A19": "blocked"}
LOG = ("2026-12-03T04:35:33.8216616Z SUMMARY {" + ", ".join(f'"Test{k}": "{v}"' for k, v in sorted(V005.items()))
       + ', "TestManifest": "pass", "TestNonVacuity": "pass"}\n')


def readme(states, run=RUN):
    rows = "".join(f"| {k} | what it proves | {v} |\n" for k, v in sorted(states.items()))
    return (f"# Plebian\n\n## Status\n\nFrom CI run {run} (server) on commit 4f018ff and app run 47028965058 on 6b0a7e0:\n\n"
            f"| Scenario | What it proves | State |\n|---|---|---|\n{rows}\n## Install\n\n| A01 | not the table | fail |\n")


def notes(pass_, blocked, run=RUN, fail=""):
    return (f"Plebian v0.0.5, from commit 4f018ff (server run {run}, gate green).\n\n- Pass: {pass_}.\n"
            f"- The app halves pass on both architectures.\n- Blocked: {blocked} (no live model key in CI).\n" + (f"- Fail: {fail}.\n" if fail else ""))


S = status.summary(LOG)
SERVER = ".github/workflows/server.yml"
GATE = {"server (amd64)": "success", "server (arm64)": "success"}
PUSH = {"head_sha": SHA, "path": SERVER, "event": "push", "gate": GATE}
BOTH = {"amd64": S, "arm64": S}
TRUE = {k: v + (" (server half)" if k == "A05" else "") for k, v in V005.items()}
PUBLISHED = dict(TRUE, A15="pass")
fails = []


def expect(name, got, *words):
    if words and not (got and all(any(w in d for d in got) for w in words)):
        fails.append(f"{name}: wanted a disagreement naming {words}, said {got}")
    if not words and got:
        fails.append(f"{name}: wanted none, said {got}")


expect("v0.0.5's table", status.disagreements(RUN, BOTH, readme(PUBLISHED)), "A15: 'pass' in README.md")
expect("v0.0.5's notes", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01–A18, A20", "A19")), "A15: 'pass' in the notes")
expect("a matching table", status.disagreements(RUN, BOTH, readme(TRUE)))
expect("matching notes and sha", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01–A14, A16–A18, A20", "A19", fail="A15"),
                                                      PUSH, SHA))
expect("a scenario red on one architecture", status.disagreements(RUN, {"amd64": S, "arm64": dict(S, A03="fail")}, readme(TRUE)),
       "A03: 'pass' in README.md; server run 47031998770 shows fail on arm64")
expect("a cell that is no state", status.disagreements(RUN, BOTH, readme(dict(TRUE, A04="green"))), "A04: 'green' in README.md")
expect("a scenario with no row", status.disagreements(RUN, BOTH, readme({k: v for k, v in TRUE.items() if k != "A07"})), "A07: server run")
expect("a row the run lacks", status.disagreements(RUN, BOTH, readme(dict(TRUE, A21="pass"))), "A21: in README.md, not in server run")
expect("an architecture's summary missing", status.disagreements(RUN, {"amd64": S, "arm64": None}, readme(TRUE)), "no SUMMARY for arm64")
expect("another run cited", status.disagreements(RUN, BOTH, readme(TRUE, run="47076226106")), "cites server run 47076226106, not 47031998770")
expect("notes citing the run and another", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01–A14, A16–A18, A20", "A19", fail="A15")
                                                                 + "- Built beside server run 47076226106.\n"),
       "the notes cite server run 47031998770, 47076226106, not 47031998770")
S15 = dict(S, A15="pass")
expect("a scenario twice on one state line, the same state", status.disagreements(RUN, {"amd64": S15, "arm64": S15}, readme(dict(TRUE, A15="pass")),
                                                                                  notes("A01–A18, A20, A15", "A19")),
       "A15: given 2 states in the notes ('pass', 'pass')")
expect("notes citing another run", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01–A14, A16–A18, A20", "A19", run="1", fail="A15")),
       "the notes cite server run 1")
expect("a scenario the notes leave out", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01–A14, A16–A18, A20", "A19")),
       "A15: server run 47031998770 shows fail on amd64; no A15 in the notes")
expect("a run of another commit", status.disagreements(RUN, BOTH, readme(TRUE), None, dict(PUSH, head_sha="0" * 40), SHA),
       f"tested {'0' * 40}, not {SHA}")
expect("a run of another workflow", status.disagreements(RUN, BOTH, readme(TRUE), None, dict(PUSH, path=".github/workflows/demons.yml"), SHA),
       "not of .github/workflows/server.yml")
# Run 47076245284: server.yml on pull_request, head_sha b8e0289 (the PR head) beside push run
# 47076226106 of the same head_sha; it tested refs/pull/N/merge, not b8e0289.
B8E = "b8e0289e553a4c597d952efb865978910f4e4a21"
expect("a pull_request run of the commit released", status.disagreements("47076245284", BOTH, readme(TRUE, run="47076245284"), None,
                                                                          {"head_sha": B8E, "path": SERVER, "event": "pull_request"}, B8E),
       "server run 47076245284 is a pull_request run, not a push run")
expect("a state cell capitalised as the notes' lines are", status.disagreements(RUN, BOTH, readme(dict(TRUE, A01="Pass")),
                                                                                notes("A01–A14, A16–A18, A20", "A19", fail="A15"), PUSH, SHA))
expect("a scenario given two rows", status.disagreements(RUN, BOTH, readme(TRUE).replace("| A01 |", "| A15 | what it proves | pass |\n| A01 |", 1)),
       "A15: given 2 states in README.md ('pass', 'fail')")
expect("a scenario on two lines of the notes", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01–A20", "A19", fail="A15")),
       "A15: given 2 states in the notes ('pass', 'fail')", "A19: given 2 states in the notes ('pass', 'blocked')")
expect("state words in lower case", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01–A18, A20", "A19").replace("- Pass:", "- pass:")),
       "A15: 'pass' in the notes")
for form in ("* Pass:", "**Pass:**", "Pass:", "- Pass -"):
    expect(f"notes stating scenarios as {form!r}", status.disagreements(RUN, BOTH, readme(TRUE),
                                                                        notes("A01–A18, A20", "A19").replace("- Pass:", form).replace("- Blocked:", form.replace("Pass", "Blocked"))),
           'A01: in the notes outside a state line', 'A19: in the notes outside a state line')
# v0.0.2–v0.0.5's notes: a bullet stating scenarios beside the state lines (D49).
expect("a scenario's state outside the state lines", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01–A14, A16–A18, A20", "A19", fail="A15")
                                                                          + "\n## New since v0.0.4\n- A15 passes now.\n- A05 and A06 pass on both halves: the app's.\n"),
       "A15: in the notes outside a state line", "A05: in the notes outside a state line", "A06: in the notes outside a state line")
expect("a scenario id in the notes' first line", status.disagreements(RUN, BOTH, readme(TRUE), "Plebian, A03 fixed.\n" + notes("A01–A14, A16–A18, A20", "A19", fail="A15")),
       "A03: in the notes outside a state line")
# A line ends at "\n" alone, for the state lines and the refusal alike: a lone CR or U+2028
# before "- Pass:" makes no state line, so its id is refused, not read nor passed over.
for sep in ("\r", " "):
    expect(f"a state line after a lone {sep!r}", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01–A14, A16–A18, A20", "A19", fail="A15")
                                                                       + f"## Fixes{sep}- Pass: A15 (fixed).\n"),
           "A15: in the notes outside a state line")
# A state line holds one state: a second state word, or a break str.splitlines splits on (a
# lone CR, U+2028, NEL, form feed, VT) inside it, makes it no state line, so every id on it is
# refused rather than read under the first state (D49). A CR ending the line (CRLF) is read.
for sep in (", Fail: ", "\r", "\u2028", "\x85", "\x0c", "\x0b"):
    expect(f"a state line holding {sep!r}", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01–A14, A16–A18, A20", "A19").replace(
        "A20.\n", f"A20{sep}A15\n")), "A15: in the notes outside a state line", "A01: in the notes outside a state line")
expect("notes with CRLF", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01–A14, A16–A18, A20", "A19", fail="A15").replace("\n", "\r\n")))
expect("ranges written with a hyphen", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01-A14, A16-A18, A20", "A19", fail="A15")))
expect("a hyphen range over a red scenario", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01-A18, A20", "A19")),
       "A15: 'pass' in the notes")
expect("state lines in any case, read whole", status.disagreements(RUN, BOTH, readme(TRUE), notes("A01–A14, A16–A18, A20", "A19", fail="A15")
                                                                   .replace("- Pass:", "- PASS:").replace("- Fail:", "- fail:")))
# D53: the cited run's Release gate red (a test of the proof, or A01 failing and the table
# saying so) on either architecture refuses the release; without --sha it is not read.
for job, c in (("server (arm64)", "failure"), ("server (amd64)", "cancelled"), ("server (amd64)", None),
               ("server (arm64)", "skipped"), ("server (amd64)", "neutral")):
    expect(f"a run whose gate job {job} concluded {c}", status.disagreements(RUN, BOTH, readme(TRUE), None, dict(PUSH, gate=dict(GATE, **{job: c})), SHA),
           f"server run 47031998770's gate job {job} concluded {c}, not success")
expect("a run with no gate jobs", status.disagreements(RUN, BOTH, readme(TRUE), None, dict(PUSH, gate={}), SHA),
       "gate job server (amd64) concluded None", "gate job server (arm64) concluded None")
expect("a red gate without --sha", status.disagreements(RUN, BOTH, readme(TRUE), None, dict(PUSH, gate=dict(GATE, **{"server (arm64)": "failure"}))))
expect("notes naming no scenario", status.disagreements(RUN, BOTH, readme(TRUE), "Plebian v0.0.6: the server and the APK. A100 and BA15 are no ids.\n"))


def main(text, *args, notes=None):
    """status.main on README text (and notes text, as --notes), the run fetched as server run RUN of SHA."""
    with tempfile.TemporaryDirectory() as d:
        path, npath = os.path.join(d, "README.md"), os.path.join(d, "v0.0.5.md")
        for p, t in ((path, text), (npath, notes or "")):
            with open(p, "w", encoding="utf-8") as f:
                f.write(t)
        with contextlib.redirect_stdout(io.StringIO()) as out:
            code = status.main(["check", path, *args] + (["--notes", npath] if notes is not None else []))
    return code, out.getvalue()


# fetch, gh answering from canned bodies: the run, its jobs (filter=all adds the first attempt's,
# which passed A03 on arm64), and each job's log by id; arm64 alone shows A03 fail.
ARM = dict(V005, A03="fail")
JOBS = [{"id": 11, "name": "plan", "conclusion": "success"}, {"id": 12, "name": "server (amd64)", "conclusion": "success"},
        {"id": 13, "name": "server (arm64)", "conclusion": "success"}, {"id": 14, "name": "gate", "conclusion": "success"}]
OLD = [{"id": 2, "name": "server (amd64)", "conclusion": "failure"}, {"id": 3, "name": "server (arm64)", "conclusion": "failure"}]


def log(states):
    return "SUMMARY " + json.dumps({f"Test{k}": v for k, v in states.items()}) + "\n"


def canned(failing=(), jobs_latest=JOBS):
    base = f"repos/{{owner}}/{{repo}}/actions/runs/{RUN}"
    bodies = {base: json.dumps({k: v for k, v in PUSH.items() if k != "gate"})}
    for f, jobs in (("latest", jobs_latest), ("all", jobs_latest + OLD)):
        bodies[f"{base}/jobs?filter={f}&per_page=100&page=1"] = json.dumps({"total_count": len(jobs), "jobs": jobs})
    for i, states in ((12, V005), (13, ARM), (2, V005), (3, V005)):
        bodies[f"repos/{{owner}}/{{repo}}/actions/jobs/{i}/logs"] = log(states)

    def gh(path):
        if path not in bodies or any(path.endswith(f"/jobs/{i}/logs") for i in failing):
            raise status.GhFailed(path, "gh: Not Found (HTTP 404)")
        return bodies[path].encode()
    return gh


real_gh = status.gh
status.gh = canned()
got = status.fetch(RUN)
if got != (PUSH, {"amd64": status.summary(log(V005)), "arm64": status.summary(log(ARM))}):
    fails.append(f"fetch: wanted the run and amd64 A03 pass, arm64 A03 fail from the latest attempt's gate jobs, got {got}")
status.gh = canned(failing=(13,))
with contextlib.redirect_stderr(io.StringIO()) as err:
    got = status.fetch(RUN)
if got[1]["arm64"] is not None or got[1]["amd64"] != S:
    fails.append(f"fetch: a log that cannot be fetched read as a summary: {got}")
# gh's reason for a log it could not fetch is said, on one line, never swallowed.
if err.getvalue() != "arm64: the log of job 13 could not be fetched: gh: Not Found (HTTP 404)\n":
    fails.append(f"fetch: a log that cannot be fetched: wanted gh's reason on stderr, got {err.getvalue()!r}")
# show exits 1 when an architecture has no SUMMARY (server.yml's status job), 0 when both have.
for failing, want in (((13,), 1), ((), 0)):
    status.gh = canned(failing=failing)
    with contextlib.redirect_stdout(io.StringIO()) as out, contextlib.redirect_stderr(io.StringIO()):
        code = status.main(["show", RUN])
    if code != want or ("arm64: no SUMMARY" in out.getvalue()) != bool(want):
        fails.append(f"show, logs failing {failing}: wanted exit {want}, got {code}: {out.getvalue()}")
expect("fetch: an architecture's log not fetched", status.disagreements(RUN, got[1], readme(TRUE), None, got[0], SHA), "no SUMMARY for arm64")
status.gh = canned(jobs_latest=[dict(j, conclusion="failure") if j["id"] == 13 else j for j in JOBS])
got = status.fetch(RUN)
if got[0].get("gate") != dict(GATE, **{"server (arm64)": "failure"}):
    fails.append(f"fetch: the latest attempt's arm64 gate job concluded failure, read as {got[0].get('gate')}")
expect("fetch: a gate job red", status.disagreements(RUN, got[1], readme(dict(TRUE, A03="fail")), None, got[0], SHA),
       "gate job server (arm64) concluded failure, not success")
status.gh = canned(jobs_latest=[dict(j, conclusion=None) if j["id"] == 13 else j for j in JOBS])  # still running
got = status.fetch(RUN)
if got[0].get("gate") != dict(GATE, **{"server (arm64)": None}):
    fails.append(f"fetch: the latest attempt's arm64 gate job not yet concluded, read as {got[0].get('gate')}")
expect("fetch: a gate job not yet concluded", status.disagreements(RUN, got[1], readme(dict(TRUE, A03="fail")), None, got[0], SHA),
       "gate job server (arm64) concluded None, not success")
status.gh = real_gh
# first_red.py fetch, through the same gh: a job's log it cannot fetch is passed over with
# gh's reason on stderr, the other jobs read.
import first_red  # noqa: E402


def red_gh(path):
    if path.endswith("/jobs/22/logs"):
        raise status.GhFailed(path, "gh: Not Found (HTTP 404)")
    if path.endswith("/logs"):
        return b"RESULT {}\n"
    if "/jobs?" in path:
        return json.dumps({"total_count": 2, "jobs": [{"id": 21, "name": "acceptance (a)"}, {"id": 22, "name": "app"}]}).encode()
    return json.dumps({"name": "server", "head_sha": SHA, "created_at": "2026-12-03T00:00:00Z"}).encode()


first_red.gh = red_gh
with contextlib.redirect_stderr(io.StringIO()) as err:
    got = first_red.fetch({}, RUN)
if (got, err.getvalue()) != ([], f"{RUN} app: no log (gh: Not Found (HTTP 404))\n"):
    fails.append(f"first_red.fetch, a log gh could not fetch: wanted ([], gh's reason on stderr), got {(got, err.getvalue())}")
first_red.gh = real_gh

# gh tries a failed GET again, RETRIES more times (release.yml's curl --retry 5), waiting 1 s
# and doubling; after the last failure its error stands as before. A stand-in gh on PATH fails
# its first calls, counted in a file.
with tempfile.TemporaryDirectory() as d:
    (Path(d) / "gh").write_text(f"#!/bin/sh\nn=$(cat {d}/n 2>/dev/null || echo 0); echo $((n + 1)) > {d}/n\n"
                                f"[ \"$n\" -ge \"$(cat {d}/fails)\" ] && echo \"$2\" && exit 0\necho flake >&2; exit 1\n")
    os.chmod(Path(d) / "gh", 0o755)
    path = os.environ["PATH"]
    os.environ["PATH"] = d + os.pathsep + path
    for fails_first, want in ((2, (b"x/y\n", 3, [1, 2])), (status.RETRIES + 1, ("GhFailed: flake", status.RETRIES + 1, [1, 2, 4, 8, 16]))):
        (Path(d) / "fails").write_text(str(fails_first))
        (Path(d) / "n").unlink(missing_ok=True)
        waits = []
        try:
            got = status.gh("x/y", sleep=waits.append)
        except status.GhFailed as e:
            got = f"{type(e).__name__}: {e.reason}" if e.path == "x/y" else e
        tries = int((Path(d) / "n").read_text())
        if (got, tries, waits) != want:
            fails.append(f"gh: a GET failing {fails_first} times: wanted {want} (result, tries, waits), got {(got, tries, waits)}")
    # Called as fetch calls it, no sleep given: it waits through time.sleep, here a stand-in, every
    # wait doubling to the last (D60).
    (Path(d) / "fails").write_text(str(status.RETRIES + 1))
    (Path(d) / "n").unlink(missing_ok=True)
    waits, real_time = [], status.time
    status.time = types.SimpleNamespace(sleep=waits.append)
    try:
        got = status.gh("x/y")
    except status.GhFailed as e:
        got = type(e).__name__
    finally:
        status.time = real_time
    if (got, waits) != ("GhFailed", [1, 2, 4, 8, 16]):
        fails.append(f"gh: a GET failing {status.RETRIES + 1} times, no sleep given: wanted ('GhFailed', [1, 2, 4, 8, 16]) "
                     f"(result, waits through time.sleep), got {(got, waits)}")
    os.environ["PATH"] = path

# A gh that refuses to print a body holding terminal escape sequences names the flag that lets
# it (a job's log holds them): it is given the flag at once, no try spent and no wait. A gh
# without that guard does not know the flag and is never given it.
GUARD = ("[ \"$3\" = --allow-escape-sequences ] && printf 'a\\033[36;1mb\\n' && exit 0\n[ -n \"$3\" ] && echo \"unknown flag: $3\" >&2 && exit 1\n"
         "echo 'the response contains terminal escape sequences; pass --allow-escape-sequences to output it anyway' >&2; exit 1\n")
PLAIN = "[ -n \"$3\" ] && echo \"unknown flag: $3\" >&2 && exit 1\necho \"$2\"\n"
for name, body, want in (("a guarding gh", GUARD, (b"a\x1b[36;1mb\n", 2, [])), ("a gh without the guard", PLAIN, (b"x/y\n", 1, []))):
    with tempfile.TemporaryDirectory() as d:
        (Path(d) / "gh").write_text(f"#!/bin/sh\nn=$(cat {d}/n 2>/dev/null || echo 0); echo $((n + 1)) > {d}/n\n" + body)
        os.chmod(Path(d) / "gh", 0o755)
        path = os.environ["PATH"]
        os.environ["PATH"] = d + os.pathsep + path
        waits = []
        try:
            got = status.gh("x/y", sleep=waits.append)
        except status.GhFailed as e:
            got = f"{type(e).__name__}: {e.reason}"
        os.environ["PATH"] = path
        tries = int((Path(d) / "n").read_text())
        if (got, tries, waits) != want:
            fails.append(f"gh, {name}: wanted {want} (result, tries, waits), got {(got, tries, waits)}")

# A GET that fails for good, a gh that is not on PATH, or a gh that names the flag in every
# refusal (it is given the flag once, then tried as any other): the command ends with exit 1
# and gh's reason on one line, no traceback (D79), for status.py and for first_red.py, which
# imports gh. Each runs in its own python, time.sleep stood in for, bounded by the waits a
# real gh() spends (1 + 2 + 4 + 8 + 16 s) so a loop without end is a red, not a hang.
HERE = os.path.dirname(os.path.abspath(__file__))
BOUND = sum(2 ** i for i in range(status.RETRIES))
RUNS = "repos/{owner}/{repo}/actions/runs/1"
# counted with shell builtins alone: PATH holds the stand-in's directory only
COUNT = "n=0; [ -f \"$D/n\" ] && read n < \"$D/n\"; echo $((n + 1)) > \"$D/n\"; echo \"$*\" >> \"$D/calls\"\n"
NAMES = "echo 'the response contains terminal escape sequences; pass --allow-escape-sequences to output it anyway' >&2; exit 1\n"
for name, gh_body, call, want_tries, want_err in (
    ("status.py show, the run not found", "echo 'gh: Not Found' >&2; echo '(HTTP 404)' >&2; exit 1\n", "import status; sys.exit(status.main(['show', '1']))",
     status.RETRIES + 1, f"gh api {RUNS} failed: gh: Not Found (HTTP 404)\n"),
    ("status.py check, the jobs page refused", "case \"$2\" in */jobs*) echo 'HTTP 403: Resource not accessible by integration' >&2; exit 1 ;; esac\n"
     "echo '{\"head_sha\": \"0\", \"path\": \"x\", \"event\": \"push\"}'\n",
     "import status; sys.exit(status.main(['check', '/dev/null', '--run', '1']))", status.RETRIES + 2,
     f"gh api {RUNS}/jobs?filter=latest&per_page=100&page=1 failed: HTTP 403: Resource not accessible by integration\n"),
    ("first_red.py fetch, the run not found", "echo 'gh: Not Found (HTTP 404)' >&2; exit 1\n", "import first_red; sys.exit(first_red.main(['fetch', '1']))",
     status.RETRIES + 1, f"gh api {RUNS} failed: gh: Not Found (HTTP 404)\n"),
    ("status.py show, no gh on PATH", None, "import status; sys.exit(status.main(['show', '1']))", 0,
     f"gh api {RUNS} failed: No such file or directory: gh\n"),
    ("gh() and a gh naming the flag in every refusal", NAMES, "import status; status.gh('x/y')", status.RETRIES + 2,
     "gh api x/y failed: the response contains terminal escape sequences; pass --allow-escape-sequences to output it anyway\n"),
):
    with tempfile.TemporaryDirectory() as d:
        if gh_body is not None:
            (Path(d) / "gh").write_text(f"#!/bin/sh\nD={d}\n" + COUNT + gh_body)
            os.chmod(Path(d) / "gh", 0o755)
        code = f"import sys, types; sys.path.insert(0, {HERE!r}); import status; status.time = types.SimpleNamespace(sleep=lambda s: None); {call}"
        # its own session, so a timeout ends the stand-in gh with it and d holds still to be read
        p = subprocess.Popen([sys.executable, "-I", "-c", code], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
                             cwd=d, env=dict(os.environ, PATH=d), start_new_session=True)
        try:
            err = p.communicate(timeout=BOUND)[1]
            got = (p.returncode, err)
        except subprocess.TimeoutExpired:
            os.killpg(p.pid, signal.SIGKILL)
            p.communicate()
            got = ("no end", f"after {BOUND} s")
        tries = int((Path(d) / "n").read_text()) if (Path(d) / "n").exists() else 0
        calls = (Path(d) / "calls").read_text().splitlines() if (Path(d) / "calls").exists() else []
        flags = max([c.split().count(status.ESCAPES) for c in calls] or [0])
        if got != (1, want_err) or tries != want_tries or flags > 1:
            fails.append(f"{name}: wanted exit 1 saying {want_err!r} after {want_tries} gh calls, the flag given at most once; "
                         f"got {got} after {tries} calls, the flag given {flags} times on one")

status.fetch = lambda run_id: (PUSH, BOTH) if run_id == RUN else (_ for _ in ()).throw(AssertionError(run_id))
for name, got, want in [
    ("main: a matching README, the commit released", main(readme(TRUE), "--sha", SHA), 0),
    ("main: the run tested another commit", main(readme(TRUE), "--sha", "0" * 40), 1),
    ("main: a README citing two runs", main(readme(TRUE).replace("on 6b0a7e0:", "on 6b0a7e0, server run 47076226106:"), "--sha", SHA), 1),
]:
    if got[0] != want:
        fails.append(f"{name}: wanted exit {want}, got {got[0]}: {got[1]}")
# The CLI reads the notes as the string is read: a lone CR splits no line, a UTF-8 BOM
# (Notepad's) is no part of the first line, CRLF is read.
for name, text, want in (("a lone CR before a state line", notes("A01–A14, A16–A18, A20", "A19", fail="A15") + "## Fixes\r- Pass: A15 (fixed).\n",
                          "A15: in the notes outside a state line"),
                         ("a BOM and CRLF", "\ufeff" + notes("A01–A14, A16–A18, A20", "A19", fail="A15").split("\n", 2)[2].replace("\n", "\r\n")
                          + f"From server run {RUN}.\r\n", None)):
    got = main(readme(TRUE), "--sha", SHA, notes=text)
    if (got[0], want and want in got[1]) != ((1, True) if want else (0, None)):
        fails.append(f"main: notes with {name}: wanted {want or 'exit 0'}, got {got[0]}: {got[1]}")
got = main(readme(TRUE), "--sha", SHA, notes=notes("A01–A18, A20", "A19"))
if got[0] != 1 or "DISAGREE A15: 'pass' in the notes" not in got[1]:
    fails.append(f"main: v0.0.5's notes with a README that agrees, --notes and --sha: wanted exit 1 naming A15, got {got[0]}: {got[1]}")
expect("a Status paragraph citing two runs", status.disagreements(RUN, BOTH, readme(TRUE).replace("on 6b0a7e0:", "on 6b0a7e0, server run 47076226106:")),
       "cites server run 47031998770, 47076226106, not 47031998770")
if status.summary('SUMMARY {"TestA15": "pass"}\n' + LOG) != S:
    fails.append("a log whose last SUMMARY line shows A15 fail read by an earlier one")
if status.summary("no summary here\n") is not None:
    fails.append("a log with no SUMMARY line read as one")
if fails:
    sys.exit("test_status.py: " + "\n".join(fails))
print("ok: the Status table and the notes hold the cited run's states")
