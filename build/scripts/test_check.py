#!/usr/bin/env python3
"""D38, D43 (n.proof): check.py's check_kill_test_names reports every kill_test that names
nothing, on a plan and repository built here: a Test* no file defines, a Test* in another
file than the one named before it, a path not in the repository, an assertion id of another
scenario, a single-word id no scenario has, a quoted name no file under app/ holds; and a
line naming only what exists passes. Run: python3 -I build/scripts/test_check.py"""
import importlib.util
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
if bad:
    sys.exit("test_check.py: " + "\n".join(bad))
print("ok")
