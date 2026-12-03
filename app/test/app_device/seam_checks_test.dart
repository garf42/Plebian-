// SeamChecks fails a check that has no stamp in seam_stamps.dart, whether or not it held:
// a check() first_red.py cannot see (written through an alias, or added without
// `first_red.py dart`) would otherwise print a RESULT line that counts for nothing and pass
// (n.proof D33).
import 'package:flutter_test/flutter_test.dart';

import '../support/seam_scenario.dart';
import '../support/seam_stamps.dart';

void main() {
  test('a check with no stamp fails; a stamped one that holds does not', () {
    final known = seamStamps.keys.first.split(' ');
    final stamped = SeamChecks()..call(known[0], known[1], true, '');
    expect(stamped.failed, isEmpty);
    final unstamped = SeamChecks()..call('A06', 'app_held_without_a_stamp', true, '');
    expect(unstamped.failed, hasLength(1), reason: 'a check first_red.py cannot see held and was not failed');
  });
}
