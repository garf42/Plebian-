// n.firmware in the app: the Omi page's firmware card and the update it runs, over the
// device seam with an Omi's SMP server in memory (support/mem_smp.dart; the Omi simulator
// serves the same in fixture_seam_test.dart).
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/device/smp.dart';
import 'package:plebian/link.dart';

import '../support/fakes.dart';
import '../support/mem_smp.dart';
import '../support/mem_transport.dart';

class Rig {
  Rig(this.api, this.link, this.t, this.smp, this.image, this.hash);
  final FakeApi api;
  final Link link;
  final MemTransport t;
  final MemSmp smp;
  final Uint8List image, hash;
}

/// A linked Omi of [model] on [firmware], and a server whose release carries Plebian's build
/// of 3.0.24 when [packaged].
Future<Rig> rig({String firmware = '3.0.24', String model = 'Omi CV 1', bool packaged = true, bool running = false}) async {
  final (image, hash) = signedImage('3.0.24', List.generate(10000, (i) => i * 7 & 0xFF));
  final (stock, stockHash) = signedImage('3.0.24', List.generate(9000, (i) => i * 3 & 0xFF));
  final api = FakeApi();
  if (packaged) {
    api.routes['GET /v1/firmware'] = MemSmp.meta('3.0.24', hash, image.length);
    api.blobs['/v1/firmware/images/0'] = image;
  }
  final t = MemTransport(firmware: firmware, model: model)..onStorage = (_) {};
  final smp = MemSmp(t, running: running ? hash : stockHash, runningVersion: firmware);
  expect(stock, isNotEmpty);
  final link = Link(api: api, dir: Directory.systemTemp.createTempSync('plebian'), notifier: FakeNotifier());
  await link.attachOmi(t);
  await link.checkFirmware();
  return Rig(api, link, t, smp, image, hash);
}

void main() {
  test('the card offers the package only to the Omi it is built for, and not once it runs it', () async {
    expect((await rig()).link.firmware?.version, '3.0.24');
    expect((await rig()).link.firmware?.tag, 'Omi_CV1_v3.0.24');
    expect((await rig(firmware: '3.0.23')).link.firmware, isNull, reason: 'another firmware revision');
    expect((await rig(model: 'Omi DevKit 2')).link.firmware, isNull, reason: 'another model');
    expect((await rig(packaged: false)).link.firmware, isNull, reason: 'a release CI built no package for');
    expect((await rig(running: true)).link.firmware, isNull, reason: 'the Omi already runs it');
  });

  test("install runs Omi's update and the Omi comes back on the package", () async {
    final r = await rig();
    r.smp.asked.clear(); // the card's own checks
    final connects = r.t.connects;
    final progress = <double>[];
    r.link.changed.listen((_) {
      final f = r.link.firmware;
      if (f != null && f.installing) progress.add(f.progress);
    });
    await r.link.installFirmware();
    expect(r.link.firmware, isNull, reason: 'installed: nothing left to offer');
    expect(r.smp.running, r.hash);
    // The library's order for confirm-only with app settings erased (Validate, Upload,
    // EraseStorage, Confirm, Reset), then the image list read afresh after the restart.
    final uploads = r.smp.asked.where((a) => a.startsWith('upload')).toList();
    expect(r.smp.asked, ['params', 'list', ...uploads, 'erase', 'confirm', 'reset', 'list']);
    expect(uploads.length, greaterThan(1));
    expect(uploads.first, 'upload 0');
    expect(r.smp.oversized, 0, reason: 'every ATT write fits MTU - 3');
    expect(r.smp.longest, lessThanOrEqualTo(2475), reason: "every SMP packet fits the device's reassembly buffer");
    for (final u in uploads.skip(1)) {
      expect(int.parse(u.split(' ')[1]) % uploadAlignment, 0, reason: 'chunks keep 4-byte alignment');
    }
    expect(progress.last, 1.0);
    expect(r.smp.overlapped, 0, reason: 'one SMP request in flight');
    expect(r.t.connects - connects, 1, reason: 'the link is asked for only once the restart dropped it');
  });

  test("a relink's firmware check still asking the server sends its request after the update's", () async {
    final r = await rig();
    r.smp.asked.clear();
    final check = r.link.checkFirmware();
    await r.link.installFirmware();
    await check;
    expect(r.smp.overlapped, 0, reason: 'one SMP request in flight on the link');
    expect(r.smp.running, r.hash);
    expect(r.link.firmware, isNull);
  });

  test('an update the Omi does not come back on is not counted installed', () async {
    final r = await rig();
    r.smp.refuseBoot = true;
    await r.link.installFirmware();
    expect(r.link.firmware?.failed, isTrue);
    expect(r.link.firmware?.installing, isFalse);
  });

  test('the update waits for the battery Omi\'s app asks for', () async {
    final r = await rig();
    r.link.omi!.battery = firmwareMinBattery - 1;
    r.smp.asked.clear();
    await r.link.installFirmware();
    expect(r.smp.asked, isEmpty);
  });

  // n.firmware D13 kill test: Omi's app starts an update while the Omi charges at any level
  // (omi@2fd0a9d app/lib/utils/firmware_update_battery.dart canStartFirmwareUpdate).
  test('a charging Omi below the battery line updates', () async {
    final r = await rig();
    r.link.omi!
      ..battery = firmwareMinBattery - 1
      ..charging = true;
    r.smp.asked.clear();
    await r.link.installFirmware();
    expect(r.smp.asked, isNotEmpty, reason: 'the update started on the charger');
    expect(r.link.firmware, isNull, reason: 'and the Omi came back on the package');
  });

  test('chunk sizes are the library\'s', () {
    // First packet: 8 header + map 2 + "data" 5 + "off" 4 + off 1 + "len" 4 + len 3 + "sha" 4 + 2 + 32.
    expect(chunkSize(2475, 0, 10000, 0), (2475 - 65 - 3) ~/ 4 * 4);
    expect(chunkSize(2475, 2404, 10000, 0), (2475 - 22 - 3) ~/ 4 * 4);
    expect(chunkSize(2475, 9000, 10000, 0), 1000, reason: 'the last chunk is what is left');
  });
}
