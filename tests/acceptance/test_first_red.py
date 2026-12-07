#!/usr/bin/env python3
"""D11, D13, D28, D39 (n.proof): the first_red record keeps each assertion's earliest red, an
undriven red counts for its scenario, a driven red is kept beside an earlier undriven one, an assertion site with no red is reported (check.py
fails on it), a red counts only for the predicate it was seen with (its stamp), the app's
A05/A06 halves are sites stamped alike, and a record entered by hand counts for nothing. Run:
python3 -I tests/acceptance/test_first_red.py"""
import json
import os
import sys
import tempfile
from pathlib import Path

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
r = rec.get(("A05/words_heard", ST, True))
if not r or r["where"] != "run 1" or not r["undriven"] or len({k[:2] for k in rec}) != 1:
    sys.exit(f"test_first_red.py: the earliest stamped red is not the one kept (or a green or an unstamped line was kept): {rec}")
# D39: the drive's red is kept beside an earlier undriven red of the same predicate, at its
# own earliest sighting, and missing(driven=True) counts it alone.
d = rec.get(("A05/words_heard", ST, False))
if not d or d["where"] != "run 2" or d["undriven"] or len(rec) != 2:
    sys.exit(f"test_first_red.py: a driven red is not kept beside the undriven one: {sorted(rec)}")
if any(k.startswith("*/words_heard@") for k in first_red.missing(rec, driven=True)) or \
        not any(k.startswith("*/words_heard@") for k in first_red.missing({k: v for k, v in rec.items() if k[2]}, driven=True)):
    sys.exit("test_first_red.py: missing(driven=True) counts an undriven red as the drive's, or not the drive's own")
gone = first_red.missing(rec)
if any(k.startswith("*/words_heard@") for k in gone) or not any(k.startswith("A09/who_and_when_in_view@") for k in gone):
    sys.exit(f"test_first_red.py: missing() reports {gone[:5]}… for a record holding only A05/words_heard")
if not any(k.startswith("*/heard_row_landed@") for k in gone):
    sys.exit("test_first_red.py: a helper's site (assertA05's heard_row_landed) with no red is not reported")

# A drive of a scenario's assertions under a case of its own ("A19/echo", TestA19StandIn) is
# that scenario's driven red.
case = {}
first_red.merge(case, LATE.replace('"A05"', '"A05/echo"'), "run 4")
if list(case) != [("A05/words_heard", ST, False)]:
    sys.exit(f"test_first_red.py: a red under the case A05/echo is not A05/words_heard's driven red: {sorted(case)}")

# D13: a red seen with another predicate under the same id is no red for this one.
old = {("A05/words_heard", "0" * 12, True): dict(r, stamp="0" * 12)}
if f"*/words_heard@{ST}" not in first_red.missing(old):
    sys.exit("test_first_red.py: a red stamped for another predicate stands for words_heard's")

# The stamp follows the predicate alone: not its id, message, spacing or line breaks.
A = 'register(Scenario{ID: "A99", Assert: func() {\n\tc.Check("x", a == (1), "(%d)", n)\n}})'
B = 'register(Scenario{ID: "A99", Assert: func() {\n\tc.Check("y",\n\t\ta ==  (1),\n\t\t"other words: %d", n)\n}})'
C = 'register(Scenario{ID: "A99", Assert: func() {\n\tc.Check("x", a == (2), "(%d)", n)\n}})'
sa, sb, sc = ({st for _, _, st in first_red.sites({"a.go": t})} for t in (A, B, C))
if sa != sb or sa == sc or len(sa) != 1:
    sys.exit(f"test_first_red.py: stamps {sa} {sb} {sc}: a reworded or rewrapped call moved its stamp, or a changed predicate kept it")

# The app's A05/A06 halves: a check('<scenario>', '<id>', <predicate>, <why>) site is stamped
# from its predicate as a c.Check call is, belongs to the scenario it names, and counts as
# a site missing() reports; seam_stamps.dart is what `dart` writes from the sources.
DA = "  check('A99', 'x', a == (1), 'why $n');\n"
DB = "  check(\n      'A99', 'y',\n      a ==  (1),\n      'other words');\n"
DC = "  check('A99', 'x', a == (2), 'why $n');\n"
da, db, dc = (first_red.dart_sites(t) for t in (DA, DB, DC))
if {st for *_, st in da} != sa or {st for *_, st in db} != sa or {st for *_, st in dc} != sc or {sc for sc, *_ in da} != {"A99"}:
    sys.exit(f"test_first_red.py: app-half stamps {da} {db} {dc} are not the c.Check stamps {sa} {sc} of the same predicates")
if not any(k.startswith("A05/app_") for k in first_red.missing({})):
    sys.exit("test_first_red.py: an app-half site with no red is not reported")
if first_red.dart_stamps() != first_red.SEAM_STAMPS.read_text():
    sys.exit("test_first_red.py: seam_stamps.dart is not what first_red.py dart writes from seam_scenario.dart")

# D28: a record with other fields than merge writes (entered by hand, not read from a run's
# log) counts for nothing, and foreign() names it.
hand = {"assertion": "A05/words_heard", "stamp": ST, "at": "2026-11-01T00:00:00Z", "where": "a box, by hand", "why": ""}
written = dict(hand, assertion="A09/who_and_when_in_view", undriven=False)
with tempfile.TemporaryDirectory() as d:
    p = Path(d) / "first_red.jsonl"
    p.write_text(json.dumps(hand) + "\n" + json.dumps(written) + "\n")
    got, odd = first_red.load(p), first_red.foreign(p)
if ("A05/words_heard", ST, False) in got or ("A09/who_and_when_in_view", ST, False) not in got or [r["assertion"] for r in odd] != ["A05/words_heard"]:
    sys.exit(f"test_first_red.py: a record entered by hand counts: loaded {sorted(got)}, named {odd}")
print("ok: the earliest stamped red is kept, an undriven red counts, a driven red is kept beside it, a site with none is reported, a red counts only "
      "for its own predicate, app-half sites are stamped alike, a record entered by hand counts for nothing")
