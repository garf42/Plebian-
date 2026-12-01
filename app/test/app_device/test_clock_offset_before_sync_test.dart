// n.app_device D4 kill test: stored audio lands at device time plus the
// offset the Omi's clock had while it recorded (wall = device + offset, the
// server's X-Omi-Clock-Offset-Ms), so the time sync reads the device clock
// before it writes the phone's.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/device/omi_device.dart';
import 'package:plebian/device/omi_protocol.dart';
import 'package:plebian/link.dart';

import '../support/fakes.dart';
import 'test_delete_after_confirm_test.dart' show ringOmi;

void main() {
  test("an Omi clock 37 minutes ahead: stored audio is posted with the offset that brings it to the wall time it was heard", () async {
    const heard = 1763220000; // wall seconds of the first stored record
    const ahead = 37 * 60; // the device clock runs this far ahead of the phone's
    const now = heard + 10; // the phone reconnects ten seconds later
    final t = ringOmi(ts0: heard + ahead)..deviceClockS = now + ahead;
    final api = FakeApi();
    final link = Link(api: api, dir: Directory.systemTemp.createTempSync('plebian'), notifier: FakeNotifier());
    final d = OmiDevice(t, nowMs: () => now * 1000);
    await d.start();
    link
      ..omi = d
      ..omiConnected = true;
    await link.syncStorage(d);

    final f = api.sent('/v1/audio/files').first;
    final device = int.parse(f.headers['X-Omi-File-Timestamp']!), offset = int.parse(f.headers['X-Omi-Clock-Offset-Ms']!);
    expect(offset, -ahead * 1000);
    expect(device + offset, heard * 1000);
    expect(t.writesTo(timeWrite).single, u32le(now), reason: 'and the clock is set to the phone\'s after it is read');
  });
}
