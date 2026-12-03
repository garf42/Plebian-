#!/usr/bin/env python3
"""D3 (n.proof): a scenario that passes in one run and fails in the other fails the gate;
it never passes on a retry. D50: a test about the proof itself, red or skipped, fails the
release gate, and so does one a shard runs that printed no result in either run (D52), and so
does a disagreement of the two runs the comparator printed (D55); a why's words are never the
SUMMARY (D56), and neither is a name (D58); a comparator that crashed while printing leaves no SUMMARY,
which the gate reads as red, and so are results it cannot read or a SUMMARY that is no JSON
object (D57, D59, D65); main's SUMMARY is the last line it prints, so status.py reads main's
states (D64). Run: python3 -I tests/acceptance/test_compare_runs.py"""
import contextlib
import io
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import compare_runs  # noqa: E402

PASS = "=== RUN   TestA05\nRESULT {\"scenario\":\"A05\",\"assertion\":\"words_heard\",\"pass\":true}\n--- PASS: TestA05 (1.00s)\n"
FAIL = "=== RUN   TestA05\nRESULT {\"scenario\":\"A05\",\"assertion\":\"words_heard\",\"pass\":false,\"why\":\"heard nothing\"}\n--- FAIL: TestA05 (1.00s)\n"


def run(a, b):
    with tempfile.TemporaryDirectory() as d:
        pa, pb = os.path.join(d, "1.log"), os.path.join(d, "2.log")
        open(pa, "w").write(a)
        open(pb, "w").write(b)
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = compare_runs.main(pa, pb)
    summary = json.loads([l for l in out.getvalue().splitlines() if l.startswith("SUMMARY ")][0][8:])
    return code, summary


for a, b in ((PASS, FAIL), (FAIL, PASS)):
    code, s = run(a, b)
    if code == 0 or s.get("TestA05") != "fail":
        sys.exit(f"test_compare_runs.py: a scenario that passed in one run of two came out {s.get('TestA05')!r} (exit {code})")
code, s = run(PASS, PASS)
if code != 0 or s.get("TestA05") != "pass":
    sys.exit(f"test_compare_runs.py: a scenario that passed in both runs came out {s.get('TestA05')!r} (exit {code})")

# The SUMMARY of server run 47076226106, amd64 and arm64 alike: A15 red, A19 blocked, every
# test of the proof pass.
RUN = json.loads('{"TestA01": "pass", "TestA02": "pass", "TestA03": "pass", "TestA04": "pass", "TestA05": "pass", "TestA06": "pass", "TestA07": "pass", "TestA08": "pass", "TestA09": "pass", "TestA10": "pass", "TestA11": "pass", "TestA12": "pass", "TestA13": "pass", "TestA14": "pass", "TestA15": "fail", "TestA16": "pass", "TestA17": "pass", "TestA18": "pass", "TestA19": "blocked", "TestA20": "pass", "TestAddedKeepsToWhatTheBoxLacks": "pass", "TestAddedRunsWithAptsHooks": "pass", "TestAddedUnitRecords": "pass", "TestAttempt": "pass", "TestCheckStamps": "pass", "TestManifest": "pass", "TestNonVacuity": "pass", "TestPackageStateIsNotInstalls": "pass", "TestProcsReadProc": "pass", "TestSitesReachEveryAssertion": "pass", "TestTreeReadsPastSkippedFile": "pass", "TestVersionIsCommitUnderTest": "pass"}')
EXPECTED = sorted(RUN)  # the tests its shards ran
if compare_runs.gate(RUN, EXPECTED):
    sys.exit(f"test_compare_runs.py: run 47076226106 (A15 red, A19 blocked, the proof's tests pass) fails the gate on {compare_runs.gate(RUN, EXPECTED)}")
# Only TestA and two digits is a scenario: TestAttempt and TestAdded* are tests of the proof.
for t, state in (("TestReadsTheOwnersFiles", "blocked"), ("TestManifest", "fail"), ("TestA02", "blocked"),
                 ("TestAttempt", "fail"), ("TestAddedUnitRecords", "fail")):
    if compare_runs.gate({**RUN, t: state}, EXPECTED) != [t]:
        sys.exit(f"test_compare_runs.py: run 47076226106 with {t} {state} fails the gate on {compare_runs.gate({**RUN, t: state}, EXPECTED)}, not [{t!r}]")
# D52: a test a shard runs that printed no result in either run (an earlier test of its shard
# panicked or hit -timeout, its run.log missing) is red; a scenario but A01–A03 absent is not.
for t, want in (("TestA01", ["TestA01"]), ("TestManifest", ["TestManifest"]), ("TestA05", []), ("TestA15", [])):
    missing = {k: v for k, v in RUN.items() if k != t}
    if compare_runs.gate(missing, EXPECTED) != want:
        sys.exit(f"test_compare_runs.py: a SUMMARY without {t} fails the gate on {compare_runs.gate(missing, EXPECTED)}, not {want}")
# A01–A03 are red when absent whether or not a shard runs them (D50).
if compare_runs.gate({k: v for k, v in RUN.items() if k != "TestA01"}, [t for t in EXPECTED if t not in compare_runs.GATE]) != ["TestA01"]:
    sys.exit("test_compare_runs.py: a SUMMARY without TestA01, which no shard runs, fails the gate on "
             f"{compare_runs.gate({k: v for k, v in RUN.items() if k != 'TestA01'}, [t for t in EXPECTED if t not in compare_runs.GATE])}, not ['TestA01']")
if compare_runs.gate(RUN, EXPECTED + ["TestSitesKeyedBySite"]) != ["TestSitesKeyedBySite"]:
    sys.exit(f"test_compare_runs.py: TestSitesKeyedBySite, which a shard runs, absent from the SUMMARY, fails the gate on "
             f"{compare_runs.gate(RUN, EXPECTED + ['TestSitesKeyedBySite'])}")


def gate_on(workflow, files, summary, results=None):
    """check_gate on a repository built here (server.yml None: not there) and a results file
    (results: its whole text or bytes, False: none, else a line and summary's SUMMARY line)."""
    with tempfile.TemporaryDirectory() as d:
        repo = Path(d)
        if workflow is not None:
            (repo / ".github" / "workflows").mkdir(parents=True)
            (repo / ".github" / "workflows" / "server.yml").write_text(workflow)
        (repo / "tests" / "acceptance").mkdir(parents=True)
        for name, tests in files.items():
            if tests is None:  # a test file that cannot be read
                (repo / "tests" / "acceptance" / name).mkdir()
                continue
            (repo / "tests" / "acceptance" / name).write_text("package acceptance\n\n" + "".join(f"func {t}(t *testing.T) {{}}\n" for t in tests))
        if isinstance(results, bytes):
            (repo / "results.txt").write_bytes(results)
        elif results is not False:  # False: no results file
            (repo / "results.txt").write_text(results if results is not None else "TestA01 pass\nSUMMARY " + json.dumps(summary) + "\n")
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            try:
                code = compare_runs.check_gate(repo / "results.txt", repo)
            except Exception as e:  # a traceback is no reason: read as what it raised
                code = f"raised {e!r}"
    return code, out.getvalue().strip()


# The shards as server.yml writes them; TestOwnerPath is the pi job's (-test.run), never in a
# SUMMARY; TestSitesKeyed is matched by a shard only in part; TestMain is no test.
WF = ("jobs:\n  acceptance:\n    strategy:\n      matrix:\n        shard: ['TestA0[1-3]|TestManifest|TestSites', 'TestA05']\n"
      "  pi:\n    steps:\n      - run: /acceptance.test -test.run '^(TestOwnerPath|TestA01)$' -test.v\n")
FILES = {"a_test.go": ["TestA01", "TestA02", "TestA03", "TestA05", "TestManifest", "TestMain"],
         "s_test.go": ["TestSites", "TestSitesKeyed", "TestOwnerPath"]}
ALL = {t: "pass" for t in ("TestA01", "TestA02", "TestA03", "TestManifest", "TestSites")}
for name, args, want in [
    ("every test a shard runs pass", (WF, FILES, ALL), (0, "gate: green")),
    ("a test of the proof absent from the SUMMARY", (WF, FILES, {k: v for k, v in ALL.items() if k != "TestSites"}), (1, "gate: red TestSites=None")),
    ("server.yml not there", (None, FILES, ALL), (1, "gate: red: what the shards run cannot be read")),
    ("a test file that cannot be read", (WF, dict(FILES, **{"zz_test.go": None}), ALL), (1, "gate: red: what the shards run cannot be read")),
    ("A01–A03 run by no shard and absent", (WF.replace("TestA0[1-3]|", ""), FILES, {k: v for k, v in ALL.items() if not k.startswith("TestA0")}),
     (1, "gate: red TestA01=None TestA02=None TestA03=None")),
    ("no shard matching a test", (WF.replace("TestA0[1-3]|TestManifest|TestSites", "TestNone").replace("'TestA05'", "'TestA5'"), FILES, ALL),
     (1, "gate: red: no shard of server.yml matches a test of tests/acceptance")),
    ("no test file", (WF, {}, ALL), (1, "gate: red: no shard of server.yml matches a test of tests/acceptance")),
]:
    got = gate_on(*args)
    if got[0] != want[0] or not got[1].startswith(want[1]):
        sys.exit(f"test_compare_runs.py: {name}: wanted {want}, got {got}")
# D55: the runs' disagreement is the gate's red, read from the results the comparator printed,
# so it fails the job whatever the exit of the step that printed them (server run 47093546755's
# arm64 job: TestA09 run1=FAIL run2=PASS, its gate green, the job failed only on that step's exit).
BOTH = "".join(f"=== RUN   {t}\n--- PASS: {t} (1.00s)\n" for t in ALL)
for name, a, b, want in [
    ("runs that disagree on A05", BOTH + FAIL, BOTH + PASS, (1, "gate: red: the two runs disagree: assertion A05/words_heard: run1=False run2=True")),
    ("runs whose assertions agree, TestA05 failing in one", BOTH + FAIL, BOTH + FAIL.replace("--- FAIL", "--- PASS"),
     (1, "gate: red: the two runs disagree: TestA05: run1=FAIL run2=PASS")),
    ("runs that agree, A05 red in both", BOTH + FAIL, BOTH + FAIL, (0, "gate: green")),
]:
    with tempfile.TemporaryDirectory() as d:
        pa, pb = os.path.join(d, "1.log"), os.path.join(d, "2.log")
        open(pa, "w").write(a)
        open(pb, "w").write(b)
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            compare_runs.main(pa, pb)
    got = gate_on(WF, FILES, None, out.getvalue())
    if got[0] != want[0] or not got[1].startswith(want[1]):
        sys.exit(f"test_compare_runs.py: {name}: wanted {want}, got {got}")
# D56: a failing assertion's why is a test's own words (a reply, a file's text): holding a line
# break and a SUMMARY line, it is no summary; the gate reads main's, and main prints a why on
# one line.
REST = "".join(f"=== RUN   {t}\n--- PASS: {t} (1.00s)\n" for t in ALL if t != "TestA01")
FORGED = ("=== RUN   TestA01\nRESULT " + json.dumps({"scenario": "A01", "assertion": "nothing_outside", "pass": False,
                                                    "why": "the box said\nSUMMARY " + json.dumps(ALL)}) + "\n--- FAIL: TestA01 (1.00s)\n")
with tempfile.TemporaryDirectory() as d:
    pa = os.path.join(d, "1.log")
    open(pa, "w").write(REST + FORGED)
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        compare_runs.main(pa, pa)
if len([l for l in out.getvalue().split("\n") if l.startswith("SUMMARY ")]) != 1:
    sys.exit(f"test_compare_runs.py: a why holding a line break and a SUMMARY line printed as a line of its own: {out.getvalue()!r}")
for name, results in (("as main prints it", out.getvalue()),
                      ("printed raw before main's", "RED A01/nothing_outside: the box said\nSUMMARY " + json.dumps(ALL) + "\nSUMMARY " + json.dumps(dict(ALL, TestA01="fail")) + "\n")):
    got = gate_on(WF, FILES, None, results)
    if got != (1, "gate: red TestA01=fail"):
        sys.exit(f"test_compare_runs.py: A01 red in both runs, its why holding a SUMMARY line with every test pass, {name}: wanted (1, 'gate: red TestA01=fail'), got {got}")
# D58: a scenario's or an assertion's name is a test's own words too, printed on one line as a
# why is: a name holding a line break and a DISAGREE line, red in both runs, is no disagreement.
for name, res in (("an assertion's name holding '\\n'", {"scenario": "A05", "assertion": "words\nDISAGREE forged: run1=True run2=False"}),
                  ("an assertion's name holding '\\r'", {"scenario": "A05", "assertion": "words\rDISAGREE forged: run1=True run2=False"}),
                  ("a scenario's name holding '\\n'", {"scenario": "A05\nDISAGREE forged: run1=True run2=False", "assertion": "words"})):
    log = BOTH + "=== RUN   TestA05\nRESULT " + json.dumps(dict(res, **{"pass": False, "why": "heard nothing"})) + "\n--- FAIL: TestA05 (1.00s)\n"
    with tempfile.TemporaryDirectory() as d:
        pa = os.path.join(d, "1.log")
        open(pa, "w").write(log)
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            compare_runs.main(pa, pa)
    got = gate_on(WF, FILES, None, out.getvalue())
    if got != (0, "gate: green"):
        sys.exit(f"test_compare_runs.py: {name} and a DISAGREE line, red in both runs: wanted (0, 'gate: green'), got {got}")
# D57, D59: a disagreement whose line cannot be encoded (a name holding a lone surrogate) crashes
# main as server.yml runs it; main prints every disagreement before its SUMMARY, so the results
# hold no SUMMARY and the gate is red with its reason, never green on what printed before.
ROOT = Path(__file__).resolve().parents[2]
CUT = {"scenario": "A05", "assertion": "words\ud800"}
with tempfile.TemporaryDirectory() as d:
    pa, pb = os.path.join(d, "1.log"), os.path.join(d, "2.log")
    open(pa, "w").write(BOTH + "=== RUN   TestA05\nRESULT " + json.dumps(dict(CUT, **{"pass": True})) + "\n--- PASS: TestA05 (1.00s)\n")
    open(pb, "w").write(BOTH + "=== RUN   TestA05\nRESULT " + json.dumps(dict(CUT, **{"pass": False, "why": "heard nothing"})) + "\n--- FAIL: TestA05 (1.00s)\n")
    p = subprocess.run([sys.executable, "-I", str(Path(compare_runs.__file__).resolve()), pa, pb], capture_output=True)
printed = p.stdout.decode("utf-8", "replace")
got = gate_on(WF, FILES, None, printed)
if p.returncode == 0 or got != (1, "gate: red: the results hold no SUMMARY line: the comparison did not finish"):
    sys.exit(f"test_compare_runs.py: runs that disagree on an assertion whose name cannot be printed: wanted main to fail and the gate "
             f"(1, 'gate: red: the results hold no SUMMARY line: …'), got exit {p.returncode}, {printed!r}, gate {got}")
for name, results in (("an empty results file", ""), ("a results file with scenario lines alone", "TestA01 pass run1=PASS run2=PASS\n")):
    got = gate_on(WF, FILES, None, results)
    if got != (1, "gate: red: the results hold no SUMMARY line: the comparison did not finish"):
        sys.exit(f"test_compare_runs.py: {name}: wanted (1, 'gate: red: the results hold no SUMMARY line: …'), got {got}")
# D65: the gate is red with its reason, never a traceback, on results it cannot read or a last
# SUMMARY that is no JSON object; bytes that are no UTF-8 are read as U+FFFD.
for name, results, want in (("no results file", False, "gate: red: the results cannot be read"),
                            ("a SUMMARY that is no JSON", "SUMMARY {not json\n", "gate: red: the last SUMMARY line is no JSON object"),
                            ("a SUMMARY that is a JSON list", "SUMMARY []\n", "gate: red: the last SUMMARY line is no JSON object")):
    got = gate_on(WF, FILES, None, results)
    if got[0] != 1 or not str(got[1]).startswith(want):
        sys.exit(f"test_compare_runs.py: {name}: wanted (1, {want!r}), got {got}")
# A name holding U+DCFF prints as the raw byte 0xff under the runner's utf-8 with surrogateescape
# (LC_ALL=C.UTF-8, as on ubuntu runners): main finishes, and A05's agreeing red is no gate.
TORN = {"scenario": "A05", "assertion": "words\udcff"}
with tempfile.TemporaryDirectory() as d:
    pa = os.path.join(d, "1.log")
    open(pa, "w").write(BOTH + "=== RUN   TestA05\nRESULT " + json.dumps(dict(TORN, **{"pass": False, "why": "x"})) + "\n--- FAIL: TestA05 (1.00s)\n")
    env = {k: v for k, v in os.environ.items() if not k.startswith(("LC_", "PYTHONIO"))} | {"LC_ALL": "C.UTF-8"}
    p = subprocess.run([sys.executable, "-I", str(Path(compare_runs.__file__).resolve()), pa, pa], capture_output=True, env=env)
got = gate_on(WF, FILES, None, p.stdout)
if p.returncode != 0 or b"\xff" not in p.stdout or got != (0, "gate: green"):
    sys.exit(f"test_compare_runs.py: A05 red in both runs, its assertion's name holding U+DCFF: wanted main exit 0 printing 0xff "
             f"and the gate (0, 'gate: green'), got exit {p.returncode}, {p.stdout[-200:]!r}, gate {got}")
# D64: main prints its SUMMARY last, after every RED line, so a why holding " SUMMARY {...}" stays
# inside its RED line before it: status.py reads the last " SUMMARY {" of a job's log (any text
# before it on its line), and the run's states it reads are main's.
import status  # noqa: E402
WHY = "heard nothing SUMMARY " + json.dumps({"TestA05": "pass"})
with tempfile.TemporaryDirectory() as d:
    pa = os.path.join(d, "1.log")
    open(pa, "w").write(BOTH + "=== RUN   TestA05\nRESULT " + json.dumps({"scenario": "A05", "assertion": "words_heard", "pass": False, "why": WHY})
                        + "\n--- FAIL: TestA05 (1.00s)\n")
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        compare_runs.main(pa, pa)
printed = [l for l in out.getvalue().split("\n") if l.strip()]
read = status.summary(out.getvalue())
if not printed[-1].startswith("SUMMARY ") or read != {"A01": "pass", "A02": "pass", "A03": "pass", "A05": "fail"}:
    sys.exit(f"test_compare_runs.py: A05 red in both runs, its why holding a SUMMARY with A05 pass: wanted main's SUMMARY last "
             f"and status.summary A05=fail, got last line {printed[-1]!r}, status.summary {read}")
# The gate as server.yml runs it, from another working directory: it reads this repository's
# server.yml and tests, found from the script's own path.
with tempfile.TemporaryDirectory() as d:
    _, _, tests = compare_runs.acceptance(ROOT)
    (Path(d) / "results.txt").write_text("SUMMARY " + json.dumps({t: "pass" for _, t in tests} | {t: "pass" for t in compare_runs.GATE}) + "\n")
    p = subprocess.run([sys.executable, "-I", str(ROOT / "tests" / "acceptance" / "compare_runs.py"), "gate", "results.txt"],
                       cwd=d, capture_output=True, text=True)
if p.returncode != 0 or p.stdout.strip() != "gate: green":
    sys.exit(f"test_compare_runs.py: compare_runs.py gate from another directory on every test of this repository pass: exit {p.returncode}, {p.stdout.strip()!r} {p.stderr.strip()[-300:]!r}")
# go test -v prints a parent's result line before its subtests' lines, indented: the parent's
# FAIL is its state, never its last subtest's PASS (n.proof D50).
SUB = ("=== RUN   TestNonVacuity\n=== RUN   TestNonVacuity/A20\n    rest_test.go:40: A20 passes on an empty store\n"
       "--- FAIL: TestNonVacuity (1.50s)\n    --- PASS: TestNonVacuity/A20 (1.49s)\nFAIL\n")
code, s = run(SUB, SUB)
if s.get("TestNonVacuity") != "fail" or compare_runs.gate({**RUN, **s}, EXPECTED) != ["TestNonVacuity"]:
    sys.exit(f"test_compare_runs.py: a parent FAIL followed by its subtest's PASS came out {s.get('TestNonVacuity')!r}, gate red on {compare_runs.gate({**RUN, **s}, EXPECTED)}")
print("ok: one passing run of two fails the scenario; a test of the proof red, skipped or absent fails the gate, and so does the runs' disagreement; a subtest's result is not its parent's")
