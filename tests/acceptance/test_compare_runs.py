#!/usr/bin/env python3
"""D3 (n.proof): a scenario that passes in one run and fails in the other fails the gate;
it never passes on a retry. D50: a test about the proof itself, red or skipped, fails the
release gate. Run: python3 -I tests/acceptance/test_compare_runs.py"""
import contextlib
import io
import json
import os
import sys
import tempfile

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
if compare_runs.gate(RUN):
    sys.exit(f"test_compare_runs.py: run 47076226106 (A15 red, A19 blocked, the proof's tests pass) fails the gate on {compare_runs.gate(RUN)}")
# Only TestA and two digits is a scenario: TestAttempt and TestAdded* are tests of the proof.
for t, state in (("TestReadsTheOwnersFiles", "blocked"), ("TestManifest", "fail"), ("TestA02", "blocked"),
                 ("TestAttempt", "fail"), ("TestAddedUnitRecords", "fail")):
    if compare_runs.gate({**RUN, t: state}) != [t]:
        sys.exit(f"test_compare_runs.py: run 47076226106 with {t} {state} fails the gate on {compare_runs.gate({**RUN, t: state})}, not [{t!r}]")
missing = dict(RUN)
del missing["TestA01"]
if compare_runs.gate(missing) != ["TestA01"]:
    sys.exit(f"test_compare_runs.py: a SUMMARY without TestA01 fails the gate on {compare_runs.gate(missing)}")
# go test -v prints a parent's result line before its subtests' lines, indented: the parent's
# FAIL is its state, never its last subtest's PASS (n.proof D50).
SUB = ("=== RUN   TestNonVacuity\n=== RUN   TestNonVacuity/A20\n    rest_test.go:40: A20 passes on an empty store\n"
       "--- FAIL: TestNonVacuity (1.50s)\n    --- PASS: TestNonVacuity/A20 (1.49s)\nFAIL\n")
code, s = run(SUB, SUB)
if s.get("TestNonVacuity") != "fail" or compare_runs.gate({**RUN, **s}) != ["TestNonVacuity"]:
    sys.exit(f"test_compare_runs.py: a parent FAIL followed by its subtest's PASS came out {s.get('TestNonVacuity')!r}, gate red on {compare_runs.gate({**RUN, **s})}")
print("ok: one passing run of two fails the scenario; a test of the proof red or skipped fails the gate; a subtest's result is not its parent's")
