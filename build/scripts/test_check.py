#!/usr/bin/env python3
"""D38, D43 (n.proof): check.py's check_kill_test_names reports every kill_test that names
nothing, on a plan and repository built here: a Test* no file defines, a Test* in another
file than the one named before it, a path not in the repository, an assertion id of another
scenario, a single-word id no scenario has, a quoted name no file under app/ holds; and a
line naming only what exists passes. Run: python3 -I build/scripts/test_check.py"""
import importlib.util
import re
import sys
import tempfile
from pathlib import Path

spec = importlib.util.spec_from_file_location("check", Path(__file__).with_name("check.py"))
check = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check)

FILES = {
    "tests/x/x_test.go": "package x\n\nfunc TestReal(t *testing.T) {}\n",
    "tests/y/y_test.go": "package y\n\nfunc TestOther(t *testing.T) {}\n",
    "app/test/a_test.dart": "void main() { testWidgets('a real check', (t) async {}); }\n",
    "tests/demons/n.x-D1.patch": "",
}
# (where, kill_test, what the report must name); None: nothing may be reported
CASES = [
    ("D1", "tests/x/x_test.go TestMissing", "TestMissing"),
    ("D2", "tests/x/x_test.go TestOther", "TestOther"),
    ("D3", "tests/x/x_test.go TestReal (tests/demons/n.x-D9.patch)", "n.x-D9.patch"),
    ("D4", "tests/x A17 deployed", "A17 deployed"),
    ("D5", "tests/x A20 deploye", "A20 deploye"),
    ("D6", 'app/test/a_test.dart "a check nobody wrote"', "a check nobody wrote"),
    ("D7", "tests/x/x_test.go TestReal; tests/y TestOther; tests/x A20 deployed, rolled_back; "
           'tests/x A05 words_heard; app/test/a_test.dart "a real check" (tests/demons/n.x-D1.patch)', None),
]
ASSERTIONS = {("A17", "page_byte_identical"), ("A20", "deployed"), ("A20", "rolled_back"), ("*", "words_heard")}

with tempfile.TemporaryDirectory() as d:
    repo = Path(d)
    for name, text in FILES.items():
        (repo / name).parent.mkdir(parents=True, exist_ok=True)
        (repo / name).write_text(text)
    nodes = repo / "build" / "nodes"
    nodes.mkdir(parents=True)
    (nodes / "n.x.md").write_text("## demons\n" + "".join(
        f"- {w}: a demon\n  kill_test: {k}\n  negative_check: pending\n" for w, k, _ in CASES))
    errors = []
    check.check_kill_test_names(nodes, repo, ASSERTIONS, errors)

bad = []
for w, _, name in CASES:
    mine = [e for e in errors if e.startswith(f"n.x/{w}:")]
    if name is None and mine:
        bad.append(f"{w} names only what exists, yet: {mine}")
    if name is not None and not any(name in e for e in mine):
        bad.append(f"{w}'s kill_test names {name}, which does not exist, and nothing said so (said: {mine})")

# D46 (n.proof): a seam's driver naming a Go test no file defines is reported; one naming
# what exists, a family by its trailing * among them, is not.
SEAMS = [
    ({"seam": "n.a->n.b", "driver": "tests/x (TestGone and kill tests); tests/x/x_test.go TestReal"}, "TestGone"),
    ({"seam": "n.b->n.c", "driver": "tests/x/x_test.go TestReal; tests/y TestOth*; acceptance A05"}, None),
    ({"seam": "n.c->n.d", "driver": "tests/y TestNone*"}, "TestNone*"),
]
with tempfile.TemporaryDirectory() as d:
    repo = Path(d)
    for name, text in FILES.items():
        (repo / name).parent.mkdir(parents=True, exist_ok=True)
        (repo / name).write_text(text)
    seam_errors = []
    check.check_seam_drivers([r for r, _ in SEAMS], repo, seam_errors)
for r, name in SEAMS:
    mine = [e for e in seam_errors if e.startswith(f"seam {r['seam']}:")]
    if name is None and mine:
        bad.append(f"{r['seam']}'s driver names only what exists, yet: {mine}")
    if name is not None and not any(f"names {name}," in e for e in mine):
        bad.append(f"{r['seam']}'s driver names {name}, which does not exist, and nothing said so (said: {mine})")
# D51 (n.proof): a test of tests/acceptance that no shard or -run pattern of server.yml reaches
# is reported; one a shard matches whole or the pi job's -test.run names is not, and neither
# is TestMain nor a test a shard matches only in part.
WF = ("jobs:\n  acceptance:\n    strategy:\n      matrix:\n        shard: ['TestA0[1-4]|TestSites', 'TestB']\n"
      "    steps:\n      - run: go test -run '^(${{ matrix.shard }})$' ./...\n"
      "  pi:\n    steps:\n      - run: /acceptance.test -test.run '^(TestOwnerPath|TestA01)$' -test.v\n")
ACC = {"TestA01": None, "TestSites": None, "TestOwnerPath": None, "TestB": None, "TestMain": None,
       "TestSitesKeyedBySite": "TestSitesKeyedBySite", "TestA05": "TestA05", "TestBB": "TestBB"}
with tempfile.TemporaryDirectory() as d:
    repo = Path(d)
    (repo / ".github" / "workflows").mkdir(parents=True)
    (repo / ".github" / "workflows" / "server.yml").write_text(WF)
    (repo / "tests" / "acceptance").mkdir(parents=True)
    (repo / "tests" / "acceptance" / "x_test.go").write_text(
        "package acceptance\n\n" + "".join(f"func {t}(t *testing.T) {{}}\n" for t in ACC))
    run_errors = []
    check.check_acceptance_runs(repo, run_errors)
for t, name in ACC.items():
    mine = [e for e in run_errors if e.split(": ")[0].endswith(f" {t}")]
    if name is None and mine:
        bad.append(f"{t} is run by server.yml, yet: {mine}")
    if name is not None and not mine:
        bad.append(f"{t} is run by no pattern of server.yml, and nothing said so (said: {run_errors})")
# D51: a repository whose server.yml is not there is reported, never read as one whose tests all run.
with tempfile.TemporaryDirectory() as d:
    (Path(d) / "tests" / "acceptance").mkdir(parents=True)
    (Path(d) / "tests" / "acceptance" / "x_test.go").write_text("package acceptance\n\nfunc TestA01(t *testing.T) {}\n")
    run_errors = []
    check.check_acceptance_runs(Path(d), run_errors)
if not any("server.yml or tests/acceptance cannot be read" in e for e in run_errors):
    bad.append(f"a repository without server.yml: wanted 'cannot be read', said {run_errors}")
# D53: release.yml's check of the cited run runs with --sha "$SHA"; without it, or without
# release.yml, the run's event, head commit and gate jobs are never read.
STEP = '      - run: |\n          notes=()\n          python3 -I tests/acceptance/status.py check README.md "${notes[@]}"%s\n'
for name, text, want in (("with --sha", STEP % ' --sha "$SHA"', None), ("without --sha", STEP % "", "--sha"),
                         ("not there", None, "release.yml cannot be read")):
    with tempfile.TemporaryDirectory() as d:
        (Path(d) / ".github" / "workflows").mkdir(parents=True)
        if text is not None:
            (Path(d) / ".github" / "workflows" / "release.yml").write_text(text)
        rel_errors = []
        check.check_release_sha(Path(d), rel_errors)
    if (want is None) != (not rel_errors) or (want and not any(want in e for e in rel_errors)):
        bad.append(f"release.yml {name}: wanted {want or 'nothing'}, said {rel_errors}")
# D54: server.yml's Release gate fails the server job: its run is the gate command alone, and
# neither it nor the step writing results.txt has continue-on-error. Mutants of the real file.
SERVER = (Path(__file__).resolve().parents[2] / ".github" / "workflows" / "server.yml").read_text()
GATE_STEP = "        run: " + check.GATE_RUN + "\n"
AGREE = "      - name: Both runs agree per assertion\n"
for name, text, want in (
        ("as it stands", SERVER, None),
        ("with || true", SERVER.replace(GATE_STEP, GATE_STEP[:-1] + " || true\n"), "alone"),
        ("with the gate on a second line", SERVER.replace(GATE_STEP, "        run: |\n          " + check.GATE_RUN + "\n          true\n"), "alone"),
        ("gate with continue-on-error", SERVER.replace(GATE_STEP, GATE_STEP + "        continue-on-error: true\n"), "continue-on-error"),
        ("agree step with continue-on-error", SERVER.replace(AGREE, AGREE + "        continue-on-error: true\n"), "continue-on-error"),
        ("gate step deleted", re.sub(r"      - name: Release gate.*\n(?:        .*\n)*", "", SERVER), "alone"),
        ("not there", None, "server.yml cannot be read")):
    if text is not None and text == SERVER and name != "as it stands":
        bad.append(f"server.yml {name}: the mutant changed nothing")
    with tempfile.TemporaryDirectory() as d:
        (Path(d) / ".github" / "workflows").mkdir(parents=True)
        if text is not None:
            (Path(d) / ".github" / "workflows" / "server.yml").write_text(text)
        gate_errors = []
        check.check_release_gate(Path(d), gate_errors)
    if (want is None) != (not gate_errors) or (want and not any(want in e for e in gate_errors)):
        bad.append(f"server.yml {name}: wanted {want or 'nothing'}, said {gate_errors}")
if bad:
    sys.exit("test_check.py: " + "\n".join(bad))
print("ok")
