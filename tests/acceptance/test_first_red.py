#!/usr/bin/env python3
"""D11 (n.proof): the first_red record keeps each assertion's earliest red, an undriven red
counts for its scenario, and an assertion site with no red is reported (check.py fails on
it). Run: python3 -I tests/acceptance/test_first_red.py"""
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import first_red  # noqa: E402

LATE = '2026-12-01T10:00:00.1Z RESULT {"scenario":"A05","assertion":"words_heard","pass":false,"why":"late"}\n'
EARLY = '2026-11-27T10:00:00.1Z RESULT {"scenario":"A05/undriven","assertion":"words_heard","pass":false,"why":"early"}\n'
GREEN = 'RESULT {"scenario":"A09","assertion":"who_and_when_in_view","pass":true}\n'

rec = {}
first_red.merge(rec, LATE, "run 2")
first_red.merge(rec, EARLY + GREEN, "run 1")
first_red.merge(rec, LATE, "run 3")
r = rec.get("A05/words_heard")
if not r or r["where"] != "run 1" or not r["undriven"] or len(rec) != 1:
    sys.exit(f"test_first_red.py: the earliest red is not the one kept (or a green was kept): {rec}")
gone = first_red.missing(rec)
if "*/words_heard" in gone or "A09/who_and_when_in_view" not in gone:
    sys.exit(f"test_first_red.py: missing() reports {gone[:5]}… for a record holding only A05/words_heard")
if not any(k.endswith("/heard_row_landed") for k in gone):
    sys.exit("test_first_red.py: a helper's site (assertA05's heard_row_landed) with no red is not reported")
print("ok: the earliest red is kept, an undriven red counts, a site with none is reported")
