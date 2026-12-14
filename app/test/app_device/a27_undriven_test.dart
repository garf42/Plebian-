// A27's app half on an app that did nothing (A27Seen as made): every check is evaluated and
// every one fails, so none holds without the drive it presupposes, as TestNonVacuity holds the
// box's half. Its RESULT lines, under A27/undriven, are the checks' undriven reds, which
// first_red.py records from the app job's log.
import 'package:flutter_test/flutter_test.dart';

import '../support/seam_scenario.dart';
import '../support/seam_stamps.dart';

void main() {
  test("A27's app half: every check is evaluated on nothing driven, and none holds", () {
    final check = SeamChecks(run: 'undriven');
    a27OwnNode(A27Seen(), 'the commit under test', check);
    final sites = {for (final k in seamStamps.keys) if (k.startsWith('A27 ')) k};
    expect(sites, isNotEmpty, reason: 'seam_stamps.dart holds no A27 check');
    expect(check.passed, isEmpty, reason: 'held on nothing driven');
    expect(check.seen, sites, reason: 'every A27 check first_red.py sees is evaluated');
  });
}
