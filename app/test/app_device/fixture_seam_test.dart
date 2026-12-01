// A05/A06 app halves against the real Omi simulator and the server under test, on the
// host VM: tests/seams/serve.sh starts the server built from this commit beside its
// fixtures, its own fresh `fixture omi` among them. The same scenario runs on the emulator
// in integration_test/device_seam_test.dart.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/services.dart';

import '../support/fake_server.dart';
import '../support/real_server.dart';
import '../support/seam_scenario.dart';

void main() {
  test('double-tap in range, nothing out of range, stored audio lands late, the firmware update', () async {
    HttpOverrides.global = null; // the real network: the server and the simulator are real
    final s = await RealServer.start();
    addTearDown(s.close);
    final (base, code) = parsePair(s.link)!;
    final omi = OmiControl(s.at('omi'));
    final m = (await (await seamBoot(base, code, s.at('omi'))).open())!;
    addTearDown(m.link.close);
    await a05DoubleTap(m, omi);
    await a06OutOfRange(m, omi);
    await firmwareUpdate(m, omi);
    // Three minutes as before, with the stored file's 60 s wait now the heard row's 90 s.
  }, skip: realServerSkip ?? false, timeout: const Timeout(Duration(seconds: 210)));
}
