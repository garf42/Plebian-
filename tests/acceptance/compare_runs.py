#!/usr/bin/env python3
"""Compare two acceptance runs (separate processes): every assertion and every scenario
must have the same outcome in both, and a scenario passes only when it passes in both.
Prints, in this order, one line per scenario, one line per failing assertion of run 1
("RED <scenario>/<assertion>: <why>"), one line per disagreement ("DISAGREE <what>: run1=…
run2=…") and last a JSON summary line ("SUMMARY {...}"), so the last SUMMARY in its output is
its own (D64); a name and a why are each printed on one line; exits 1 if the runs disagree. A
crash while printing (a lone surrogate the stream's encoding does not take: under utf-8 with
surrogateescape, U+D800–U+DC7F, while U+DC80–U+DCFF print as the raw bytes 0x80–0xff) leaves no
SUMMARY line.
`compare_runs.py gate <results>` reads those lines of the printed results alone (bytes that are
no UTF-8 read as U+FFFD): it exits 1 unless the release gate holds on the last SUMMARY line,
main's own (gate, n.proof D56), and no line is a DISAGREE line, so the gate step, not the exit
of the step that printed them, holds the runs' disagreement (D55); a results file with no
SUMMARY line, one that cannot be read, or a last SUMMARY that is no JSON object is red with its
reason, so the gate fails closed on a comparator that crashed or never ran (D57, D59, D65)."""
import json
import re
import sys
from pathlib import Path

ACC_TEST = re.compile(r"^func (Test\w+)\(", re.M)
SHARDS = re.compile(r"^\s*shard:\s*\[(.*)\]\s*$", re.M)
RUN_FLAG = re.compile(r"-(?:test\.)?run '([^']+)'")


def acceptance(repo):
    """What server.yml runs of tests/acceptance, read from the repository at repo: the
    acceptance matrix's shards (each as '^(<shard>)$', as the job runs it), its other literal
    -run / -test.run patterns (the pi job's), and (file, test) for every func Test* in
    tests/acceptance/*_test.go but TestMain. Raises OSError when server.yml or a test file
    cannot be read. Read by build/scripts/check.py (n.proof D51) and by gate (D52)."""
    text = (Path(repo) / ".github" / "workflows" / "server.yml").read_text()
    shards = [f"^({p})$" for line in SHARDS.findall(text) for p in re.findall(r"'([^']*)'", line)]
    runs = [p for p in RUN_FLAG.findall(text) if "${{" not in p]
    tests = [(f.name, t) for f in sorted((Path(repo) / "tests" / "acceptance").glob("*_test.go"))
             for t in ACC_TEST.findall(f.read_text()) if t != "TestMain"]
    return shards, runs, tests


def parse(path):
    tests, asserts, why = {}, {}, {}
    current, said = None, {}
    for line in open(path, encoding="utf-8", errors="replace"):
        r = re.match(r"^=== RUN\s+(Test\w+)$", line.strip())
        if r:
            current = r.group(1)
        f = re.match(r"^\s+(\w+\.go:\d+: .*)", line)
        if f and current:
            said.setdefault(current, []).append(f.group(1)[:400])
        # A top-level test's result only: go test -v indents a subtest's ("    --- PASS:
        # TestNonVacuity/A20 (1.49s)"), printed after its parent's own line (n.proof D50).
        m = re.match(r"--- (PASS|FAIL|SKIP): (Test\w+) \(", line)
        if m:
            tests[m.group(2)] = m.group(1)
            if m.group(1) == "FAIL" and m.group(2) in said:
                why[(m.group(2), "test")] = " | ".join(said[m.group(2)][-3:])
        if line.startswith("RESULT "):
            try:
                r = json.loads(line[7:])
            except json.JSONDecodeError:
                continue
            key = (r["scenario"], r["assertion"])
            asserts[key] = asserts.get(key, True) and r["pass"]
            if not r["pass"]:
                why.setdefault(key, r.get("why", ""))
    return tests, asserts, why


GATE = ("TestA01", "TestA02", "TestA03")


def gate(summary, expected):
    """What fails the release gate (n.proof D50): of A01–A03 and of every test that is not a
    scenario (TestA and two digits), a test about the proof itself, those not pass in both
    runs; blocked (skipped) is not pass. A test of the proof in expected (the tests a shard
    runs) and absent from the SUMMARY, which printed no result in either run, is not pass
    either (D52). Any other scenario's red or absence is not a gate."""
    return [t for t in sorted(set(summary) | set(GATE) | set(expected))
            if (t in GATE or not re.fullmatch(r"TestA\d\d", t)) and summary.get(t) != "pass"]


def check_gate(results, repo):
    """compare_runs.py gate: exit 1 unless the gate holds on the last SUMMARY line in results
    (D56) and results holds no DISAGREE line (D55), expecting every test a shard of repo's
    server.yml matches whole; it fails closed when server.yml or the tests cannot be read or no
    shard matches a test (D52), and when results cannot be read, hold no SUMMARY line or have a
    last SUMMARY that is no JSON object (D59, D65)."""
    try:
        shards, _, tests = acceptance(repo)
    except OSError as e:
        print(f"gate: red: what the shards run cannot be read: {e}")
        return 1
    expected = [t for _, t in tests if any(re.search(p, t) for p in shards)]
    if not expected:
        print("gate: red: no shard of server.yml matches a test of tests/acceptance")
        return 1
    try:  # main prints U+DC80–U+DCFF in a name as raw bytes (surrogateescape): no UTF-8 (D65)
        lines = open(results, encoding="utf-8", errors="replace").read().split("\n")
    except OSError as e:
        print(f"gate: red: the results cannot be read: {e}")
        return 1
    # The last SUMMARY line is main's own, printed last (D56); none: main never finished (D59).
    summaries = [l for l in lines if l.startswith("SUMMARY ")]
    if not summaries:
        print("gate: red: the results hold no SUMMARY line: the comparison did not finish")
        return 1
    try:
        s = json.loads(summaries[-1][8:])
    except ValueError as e:
        s = e
    if not isinstance(s, dict):
        print(f"gate: red: the last SUMMARY line is no JSON object: {summaries[-1][8:200]!r}")
        return 1
    bad = gate(s, expected)
    disagree = [l[9:] for l in lines if l.startswith("DISAGREE ")]
    if bad:
        print("gate: red " + " ".join(f"{t}={s.get(t)}" for t in bad))
    for d in disagree:
        print(f"gate: red: the two runs disagree: {d}")
    if not bad and not disagree:
        print("gate: green")
    return 1 if bad or disagree else 0


def one(s):
    """s on one line: a name or a why is a test's own words (D56, D58)."""
    return " ".join(str(s).split())


def main(a, b):
    ta, aa, wa = parse(a)
    tb, ab, _ = parse(b)
    disagree = []
    for k in sorted(set(aa) | set(ab)):
        if aa.get(k) != ab.get(k):
            disagree.append(f"assertion {k[0]}/{k[1]}: run1={aa.get(k)} run2={ab.get(k)}")
    summary = {}
    for t in sorted(set(ta) | set(tb)):
        x, y = ta.get(t), tb.get(t)
        if x != y:
            disagree.append(f"{t}: run1={x} run2={y}")
        state = "pass" if x == y == "PASS" else ("blocked" if x == y == "SKIP" else "fail")
        summary[t] = state
        print(f"{t:28s} {state:8s} run1={x} run2={y}")
    for (sc, asn), w in sorted(wa.items()):
        if not sc.endswith("/undriven") and "not built" not in w:
            print(f"RED {one(sc)}/{one(asn)}: {one(w)[:300]}")
    for d in disagree:
        print("DISAGREE " + one(d))
    # Last, after every RED and DISAGREE line, so a why or a name is never the last SUMMARY
    # status.py reads (D64); a crash printing a line above leaves no SUMMARY, the gate's red (D57).
    print("SUMMARY " + json.dumps(summary, sort_keys=True))
    return 1 if disagree else 0


if __name__ == "__main__":
    if sys.argv[1] == "gate":
        sys.exit(check_gate(sys.argv[2], Path(__file__).resolve().parents[2]))
    sys.exit(main(sys.argv[1], sys.argv[2]))
