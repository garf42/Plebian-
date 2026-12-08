// Every test under test/ reads the sun on one day (support/floor.dart's
// captureDay): the sun's path moves with the date, so what a floor shows at
// noon would move with the day the suite happens to run.
import 'dart:async';

import 'package:plebian/ui/light.dart';

import 'support/floor.dart';

Future<void> testExecutable(FutureOr<void> Function() testMain) async {
  Light.clock = () => captureDay;
  await testMain();
}
