#!/usr/bin/env python3
"""D11, D13 (n.proof): the first_red record keeps each assertion's earliest red, an undriven
red counts for its scenario, an assertion site with no red is reported (check.py fails on
it), and a red counts only for the predicate it was seen with: its stamp. Run:
python3 -I tests/acceptance/test_first_red.py"""
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import first_red  # noqa: E402

# words_heard is a helper's site (assertA05): its stamp as the sources stand.
ST = next(st for sc, a, st in first_red.sites() if a == "words_heard")
LATE = '2026-12-01T10:00:00.1Z RESULT {"scenario":"A05","assertion":"words_heard","pass":false,"why":"late","stamp":"%s"}\n' % ST
EARLY = '2026-11-27T10:00:00.1Z RESULT {"scenario":"A05/undriven","assertion":"words_heard","pass":false,"why":"early","stamp":"%s"}\n' % ST
GREEN = 'RESULT {"scenario":"A09","assertion":"who_and_when_in_view","pass":true,"stamp":"%s"}\n' % ST
UNSTAMPED = '2026-11-01T10:00:00.1Z RESULT {"scenario":"A05","assertion":"words_heard","pass":false,"why":"no stamp"}\n'

rec = {}
first_red.merge(rec, LATE, "run 2")
first_red.merge(rec, EARLY + GREEN + UNSTAMPED, "run 1")
first_red.merge(rec, LATE, "run 3")
r = rec.get(("A05/words_heard", ST))
if not r or r["where"] != "run 1" or not r["undriven"] or len(rec) != 1:
    sys.exit(f"test_first_red.py: the earliest stamped red is not the one kept (or a green or an unstamped line was kept): {rec}")
gone = first_red.missing(rec)
if any(k.startswith("*/words_heard@") for k in gone) or not any(k.startswith("A09/who_and_when_in_view@") for k in gone):
    sys.exit(f"test_first_red.py: missing() reports {gone[:5]}… for a record holding only A05/words_heard")
if not any(k.startswith("*/heard_row_landed@") for k in gone):
    sys.exit("test_first_red.py: a helper's site (assertA05's heard_row_landed) with no red is not reported")

# D13: a red seen with another predicate under the same id is no red for this one.
old = {("A05/words_heard", "0" * 12): dict(r, stamp="0" * 12)}
if f"*/words_heard@{ST}" not in first_red.missing(old):
    sys.exit("test_first_red.py: a red stamped for another predicate stands for words_heard's")

# The stamp follows the predicate alone: not its id, message, spacing or line breaks.
A = 'register(Scenario{ID: "A99", Assert: func() {\n\tc.Check("x", a == (1), "(%d)", n)\n}})'
B = 'register(Scenario{ID: "A99", Assert: func() {\n\tc.Check("y",\n\t\ta ==  (1),\n\t\t"other words: %d", n)\n}})'
C = 'register(Scenario{ID: "A99", Assert: func() {\n\tc.Check("x", a == (2), "(%d)", n)\n}})'
sa, sb, sc = ({st for _, _, st in first_red.sites({"a.go": t})} for t in (A, B, C))
if sa != sb or sa == sc or len(sa) != 1:
    sys.exit(f"test_first_red.py: stamps {sa} {sb} {sc}: a reworded or rewrapped call moved its stamp, or a changed predicate kept it")
print("ok: the earliest stamped red is kept, an undriven red counts, a site with none is reported, a red counts only for its own predicate")
